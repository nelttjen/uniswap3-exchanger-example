package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"payments/internal/events"
	paymentsrepo "payments/internal/repo/gen/payments"
	"payments/pkg/tokenamount"
	"payments/pkg/utils/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

var ErrUnknownNetwork = errors.New("no receive address configured for network")

type IncomingTransfer struct {
	Network   string
	TxHash    string
	Token     string // contract address, zero address for native coin
	From      string
	To        string
	AmountRaw string // raw units, decimal string
}

type Service interface {
	AssignAddress(ctx context.Context, orderID uuid.UUID, network, walletType string) error
	ProcessIncomingTransfer(ctx context.Context, t IncomingTransfer) error
}

type orderReadyPublisher interface {
	PublishOrderReady(ctx context.Context, event events.OrderReady) error
}

type service struct {
	db     *pgxpool.Pool
	logger *zap.Logger

	paymentsRepo     paymentsrepo.Querier
	events           orderReadyPublisher
	receiveAddresses map[string]map[string]string // network -> {eoa,safe} -> address
}

type ServiceParams struct {
	DB               *pgxpool.Pool
	Logger           *zap.Logger
	PaymentsRepo     paymentsrepo.Querier
	Events           orderReadyPublisher
	ReceiveAddresses map[string]map[string]string
}

func NewService(params ServiceParams) Service {
	return &service{
		db:               params.DB,
		logger:           params.Logger,
		paymentsRepo:     params.PaymentsRepo,
		events:           params.Events,
		receiveAddresses: params.ReceiveAddresses,
	}
}

func (s *service) AssignAddress(ctx context.Context, orderID uuid.UUID, network, walletType string) error {
	if walletType == "" {
		walletType = "eoa"
	}
	byType, ok := s.receiveAddresses[network]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownNetwork, network)
	}
	address, ok := byType[walletType]
	if !ok || address == "" {
		return fmt.Errorf("%w: no %s address for network %s", ErrUnknownNetwork, walletType, network)
	}

	rows, err := s.paymentsRepo.AssignPaymentAddress(ctx, s.db, paymentsrepo.AssignPaymentAddressParams{
		PaymentAddress: address,
		OrderID:        orderID,
	})
	if err != nil {
		s.logger.Error("failed to assign payment address", zap.Error(err), zap.String("orderID", orderID.String()))
		return err
	}

	if rows == 0 {
		s.logger.Info("payment address not assigned, nothing to do", zap.String("orderID", orderID.String()))
		return nil
	}

	s.logger.Info("payment address assigned",
		zap.String("orderID", orderID.String()),
		zap.String("network", network),
		zap.String("walletType", walletType),
		zap.String("address", address),
	)
	return nil
}

func (s *service) ProcessIncomingTransfer(ctx context.Context, t IncomingTransfer) error {
	order, err := s.paymentsRepo.GetWaitingOrderByPayer(ctx, s.db, paymentsrepo.GetWaitingOrderByPayerParams{
		ClientAddress: t.From,
		Network:       paymentsrepo.Networks(t.Network),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.logger.Info("transfer without a waiting order, skipping", zap.String("from", t.From), zap.String("txHash", t.TxHash))
			return nil
		}
		return fmt.Errorf("get waiting order: %w", err)
	}

	if !strings.EqualFold(order.PaymentAddress, t.To) {
		s.logger.Info("transfer to a different payment address, skipping",
			zap.String("orderID", order.ID.String()), zap.String("to", t.To), zap.String("txHash", t.TxHash))
		return nil
	}

	if !strings.EqualFold(order.TokenInAddress, t.Token) {
		s.logger.Info("transfer in a wrong token, skipping",
			zap.String("orderID", order.ID.String()),
			zap.String("expected", order.TokenInAddress), zap.String("got", t.Token),
			zap.String("txHash", t.TxHash))
		return nil
	}

	transferred, err := tokenamount.NewTokenAmountFromStringUnits(t.AmountRaw, int(order.TokenInDecimals))
	if err != nil {
		s.logger.Error("invalid amount in transfer event, skipping", zap.Error(err), zap.String("amount", t.AmountRaw), zap.String("txHash", t.TxHash))
		return nil
	}

	required, err := tokenamount.NewTokenAmountFromString(postgres.NumericToString(order.AmountIn), int(order.TokenInDecimals))
	if err != nil {
		s.logger.Error("invalid amount_in on order, skipping", zap.Error(err), zap.String("orderID", order.ID.String()))
		return nil
	}

	if transferred.Raw().Cmp(required.Raw()) < 0 {
		s.logger.Info("transfer amount below the order, skipping",
			zap.String("orderID", order.ID.String()),
			zap.String("required", required.String()), zap.String("got", transferred.String()),
			zap.String("txHash", t.TxHash))
		return nil
	}

	receivedAmount, err := transferred.ToNumeric()
	if err != nil {
		s.logger.Error("failed to convert received amount, skipping", zap.Error(err), zap.String("orderID", order.ID.String()))
		return nil
	}

	rows, err := s.paymentsRepo.MarkOrderPaymentFound(ctx, s.db, paymentsrepo.MarkOrderPaymentFoundParams{
		OrderID:       order.ID,
		TxHash:        t.TxHash,
		PaymentAmount: receivedAmount,
	})
	if err != nil {
		return fmt.Errorf("mark payment found: %w", err)
	}
	if rows == 0 {
		// re-delivered event or block re-scan: already processed
		s.logger.Info("order already has a payment, nothing to do", zap.String("orderID", order.ID.String()), zap.String("txHash", t.TxHash))
		return nil
	}

	s.logger.Info("payment found",
		zap.String("orderID", order.ID.String()),
		zap.String("txHash", t.TxHash),
		zap.String("amount", transferred.String()),
	)

	if err := s.events.PublishOrderReady(ctx, events.OrderReady{
		OrderID: order.ID.String(),
		Network: t.Network,
		Trigger: events.TriggerPaymentFound,
	}); err != nil {
		s.logger.Error("failed to publish order ready event", zap.Error(err), zap.String("orderID", order.ID.String()))
	}

	return nil
}
