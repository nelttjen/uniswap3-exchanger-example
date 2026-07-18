package order

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"api/internal/events"
	"api/internal/models"
	ordersrepo "api/internal/repo/gen/orders"
	"api/internal/services"
	"api/internal/services/exchange"
	"api/pkg/tokenamount"
	"api/pkg/utils/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

type Service interface {
	MakeOrder(ctx context.Context, params MakeOrderParams) (uuid.UUID, error)
	GetPaymentInfo(ctx context.Context, orderID, userID uuid.UUID) (ordersrepo.GetOrderPaymentInfoRow, error)
	ConfirmChangedQuote(ctx context.Context, orderID, userID uuid.UUID, newQuote decimal.Decimal) error
	DeclineChangedQuote(ctx context.Context, orderID, userID uuid.UUID) error
}

type quoterWithFee interface {
	GetQuote(ctx context.Context, tokenIn, tokenOut, amountIn string, network models.RegisteredNetwork) (exchange.CalculatedQuote, error)
}

type orderEventsProducer interface {
	PublishOrderCreated(ctx context.Context, orderID uuid.UUID, network, walletType string) error
	PublishOrderReady(ctx context.Context, event events.OrderReady) error
}

type service struct {
	db     *pgxpool.Pool
	logger *zap.Logger

	orderRepo       ordersrepo.Querier
	quoter          quoterWithFee
	events          orderEventsProducer
	paymentDeadline time.Duration
}

type ServiceParams struct {
	services.BaseParams
	Quoter          quoterWithFee
	OrderRepo       ordersrepo.Querier
	Events          orderEventsProducer
	PaymentDeadline time.Duration
}

func NewService(params ServiceParams) Service {
	s := &service{
		db:              params.DB,
		logger:          params.Logger,
		quoter:          params.Quoter,
		orderRepo:       params.OrderRepo,
		events:          params.Events,
		paymentDeadline: params.PaymentDeadline,
	}
	return s
}

func (s *service) MakeOrder(ctx context.Context, params MakeOrderParams) (uuid.UUID, error) {
	walletType := ordersrepo.WalletTypeEoa
	switch params.PaymentWalletType {
	case "", "eoa":
		walletType = ordersrepo.WalletTypeEoa
	case "safe":
		walletType = ordersrepo.WalletTypeSafe
	default:
		return uuid.Nil, ErrBadWalletType
	}

	blacklisted, err := s.orderRepo.IsWalletBlacklisted(ctx, s.db, ordersrepo.IsWalletBlacklistedParams{
		Address: params.AddressFrom,
		Network: ordersrepo.NullNetworks{Networks: ordersrepo.Networks(params.Network), Valid: true},
	})
	if err != nil {
		s.logger.Error("failed to check wallet blacklist", zap.Error(err), zap.String("address", params.AddressFrom))
		return uuid.Nil, models.ErrInternalServer
	}
	if blacklisted {
		s.logger.Warn("order creation rejected: wallet is blacklisted",
			zap.String("address", params.AddressFrom),
			zap.String("network", string(params.Network)),
			zap.String("userID", params.UserID.String()),
		)
		return uuid.Nil, ErrWalletBlacklisted
	}

	quote, err := s.quoter.GetQuote(ctx, params.TokenAddressIn, params.TokenAddressOut, params.AmountIn, params.Network)

	if err != nil {
		s.logger.Error("failed to calculate quote and fee for new order", zap.Error(err), zap.Any("params", params))
		return uuid.Nil, err
	}

	shown, err := checkQuoteInRange(params.QuotedAmountShown, params.SlippageTolerance, quote.ResultAmount)
	if err != nil {
		s.logger.Info("quote moved out of slippage tolerance",
			zap.Error(err),
			zap.String("quotedAmountShown", params.QuotedAmountShown),
			zap.String("freshAmount", quote.ResultAmount.String()),
			zap.String("slippageTolerance", params.SlippageTolerance.String()),
		)
		return uuid.Nil, err
	}

	payoutAmount := quote.ResultAmount
	payoutUSDC := quote.AmountOutUSDC
	if shown.Raw().Cmp(quote.ResultAmount.Raw()) < 0 {
		payoutAmount = shown
		payoutUSDC = scaleProRata(quote.AmountOutUSDC, shown, quote.ResultAmount)
		s.logger.Info("quote moved in our favor, paying the user by the shown quote",
			zap.String("shown", shown.String()),
			zap.String("fresh", quote.ResultAmount.String()),
		)
	}
	// our hidden income on market moves

	conv := &numericConv{}
	orderParams := ordersrepo.InitOrderParams{
		UserID:                      params.UserID,
		Status:                      ordersrepo.OrderStatusCreated,
		ExchangeDirectionID:         quote.ExchangeDirectionID,
		CommissionPercentSnapshot:   conv.str(quote.PercentFee),
		CommissionFixedUsdcSnapshot: conv.str(quote.FixedFee),
		CommissionAmountPercent:     conv.tokenAmount(quote.PercentFeeAmount),
		CommissionAmountFixed:       conv.tokenAmount(quote.FixedFeeAmount),
		AmountIn:                    conv.str(params.AmountIn),
		AmountOut:                   conv.tokenAmount(payoutAmount),
		AmountInUsdc:                conv.tokenAmountOpt(quote.AmountInUSDC),
		AmountOutUsdc:               conv.tokenAmountOpt(payoutUSDC),
		SlippageTolerance:           postgres.DecimalToNumeric(params.SlippageTolerance),
		InitialQuoteAmount:          conv.str(params.QuotedAmountShown),
		QuoteAmount:                 conv.tokenAmount(payoutAmount),
		ClientAddress:               params.AddressFrom,
		DeadlineAt:                  pgtype.Timestamptz{Time: time.Now().Add(s.paymentDeadline), Valid: true},
		PaymentWalletType:           walletType,
	}
	if conv.err != nil {
		s.logger.Error("failed to convert order amounts", zap.Error(conv.err), zap.Any("params", params))
		return uuid.Nil, conv.err
	}

	orderID, err := s.orderRepo.InitOrder(ctx, s.db, orderParams)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation && pgErr.ConstraintName == "uniq_active_order_per_wallet" {
			s.logger.Info("order creation rejected: wallet already has an active order",
				zap.String("address", params.AddressFrom),
				zap.String("userID", params.UserID.String()),
			)
			return uuid.Nil, ErrActiveOrderExists
		}
		s.logger.Error("failed to init order", zap.Error(err), zap.Any("params", params))
		return uuid.Nil, err
	}

	if err := s.events.PublishOrderCreated(ctx, orderID, string(params.Network), string(walletType)); err != nil {
		s.logger.Error("failed to publish order created event", zap.Error(err), zap.String("orderID", orderID.String()))
		// better to add created failed orders later
	}

	return orderID, nil
}

func (s *service) GetPaymentInfo(ctx context.Context, orderID, userID uuid.UUID) (ordersrepo.GetOrderPaymentInfoRow, error) {
	info, err := s.orderRepo.GetOrderPaymentInfo(ctx, s.db, ordersrepo.GetOrderPaymentInfoParams{
		ID:     orderID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ordersrepo.GetOrderPaymentInfoRow{}, ErrOrderNotFound
		}
		s.logger.Error("failed to get order payment info", zap.Error(err), zap.String("orderID", orderID.String()))
		return ordersrepo.GetOrderPaymentInfoRow{}, models.ErrInternalServer
	}

	return info, nil
}

func checkQuoteInRange(shownAmount string, tolerance decimal.Decimal, fresh *tokenamount.TokenAmount) (*tokenamount.TokenAmount, error) {
	if fresh == nil {
		return nil, ErrQuoteOutOfRange
	}

	shown, err := tokenamount.NewTokenAmountFromString(shownAmount, fresh.Decimals())
	if err != nil {
		return nil, fmt.Errorf("%w: parse shown quote amount: %v", ErrBadQuoteParams, err)
	}

	hundred := decimal.NewFromInt(100)
	if tolerance.IsNegative() || tolerance.GreaterThan(hundred) {
		return nil, fmt.Errorf("%w: slippage tolerance %s", ErrBadQuoteParams, tolerance)
	}

	minAcceptable := decimal.NewFromBigInt(shown.Raw(), 0).
		Mul(hundred.Sub(tolerance)).
		Div(hundred)

	if decimal.NewFromBigInt(fresh.Raw(), 0).LessThan(minAcceptable) {
		return nil, ErrQuoteOutOfRange
	}

	return shown, nil
}

func scaleProRata(value, part, total *tokenamount.TokenAmount) *tokenamount.TokenAmount {
	if value == nil || part == nil || total == nil || total.IsZero() {
		return nil
	}

	raw := new(big.Int).Mul(value.Raw(), part.Raw())
	raw.Quo(raw, total.Raw())
	return tokenamount.NewTokenAmountFromRaw(raw, value.Decimals())
}

func (s *service) ConfirmChangedQuote(ctx context.Context, orderID, userID uuid.UUID, newQuote decimal.Decimal) error {
	if !newQuote.IsPositive() {
		return ErrBadQuoteAmount
	}

	network, err := s.orderRepo.ConfirmChangedQuote(ctx, s.db, ordersrepo.ConfirmChangedQuoteParams{
		QuoteAmount: postgres.DecimalToNumeric(newQuote),
		OrderID:     orderID,
		UserID:      userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrQuoteChangeNotPending
		}
		s.logger.Error("failed to confirm changed quote", zap.Error(err), zap.String("orderID", orderID.String()))
		return models.ErrInternalServer
	}

	s.logger.Info("changed quote confirmed by user",
		zap.String("orderID", orderID.String()),
		zap.String("quote", newQuote.String()),
	)

	// notify orchestrator
	if err := s.events.PublishOrderReady(ctx, events.OrderReady{
		OrderID: orderID.String(),
		Network: string(network),
		Trigger: events.TriggerQuoteConfirmed,
	}); err != nil {
		s.logger.Error("failed to publish order ready event", zap.Error(err), zap.String("orderID", orderID.String()))
	}

	return nil
}

func (s *service) DeclineChangedQuote(ctx context.Context, orderID, userID uuid.UUID) error {
	rows, err := s.orderRepo.DeclineChangedQuote(ctx, s.db, ordersrepo.DeclineChangedQuoteParams{
		OrderID: orderID,
		UserID:  userID,
	})

	// refund by admin by hand
	if err != nil {
		s.logger.Error("failed to decline changed quote", zap.Error(err), zap.String("orderID", orderID.String()))
		return models.ErrInternalServer
	}
	if rows == 0 {
		return ErrQuoteChangeNotPending
	}

	s.logger.Info("changed quote declined by user, order goes to refunding", zap.String("orderID", orderID.String()))
	return nil
}
