package server

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"

	"risk/internal/config"
	"risk/internal/proto/checker"
	riskrepo "risk/internal/repo/gen/risk"
	"risk/pkg/approval"
	"risk/pkg/utils/postgres"

	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const serviceName = "risk"

// limits with money thresholds converted to decimal once at startup
type riskLimits struct {
	maxOrdersPer10Min     int64
	maxDayVolumeUSDC      decimal.Decimal
	maxRejectedPerDay     int64
	maxAddrMonthVolumeUSD decimal.Decimal
}

type RiskGRPC struct {
	checker.UnimplementedCheckServiceServer

	logger     *zap.Logger
	db         *pgxpool.Pool
	repo       riskrepo.Querier
	limits     riskLimits
	signKey    ed25519.PrivateKey
	rpcClients map[string]*ethclient.Client // network -> rpc, for payment verification
}

func NewRiskGRPC(logger *zap.Logger, db *pgxpool.Pool, repo riskrepo.Querier, cfg config.Config, signKey ed25519.PrivateKey, rpcClients map[string]*ethclient.Client) *RiskGRPC {
	return &RiskGRPC{
		logger:     logger,
		db:         db,
		repo:       repo,
		signKey:    signKey,
		rpcClients: rpcClients,
		limits: riskLimits{
			maxOrdersPer10Min:     cfg.Limits.MaxOrdersPer10Min,
			maxDayVolumeUSDC:      decimal.NewFromFloat(cfg.Limits.MaxDayVolumeUSDC),
			maxRejectedPerDay:     cfg.Limits.MaxRejectedPerDay,
			maxAddrMonthVolumeUSD: decimal.NewFromFloat(cfg.Limits.MaxAddrMonthVolumeUSD),
		},
	}
}

func (s *RiskGRPC) Health(ctx context.Context, _ *checker.CheckerEmpty) (*checker.CheckerEmpty, error) {
	return &checker.CheckerEmpty{}, nil
}

// Check runs the DB-only risk rules; blockchain-based rules (payer is a
// contract, address age) are intentionally not implemented in this service.
// All rules are evaluated so the verdict carries the full list of reasons.
func (s *RiskGRPC) Check(ctx context.Context, req *checker.CheckRequest) (*checker.CheckResponse, error) {
	orderID, err := uuid.Parse(req.OrderId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid order id: %v", err)
	}

	order, err := s.repo.GetOrderForCheck(ctx, s.db, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		s.logger.Error("failed to get order", zap.Error(err), zap.String("orderID", req.OrderId))
		return nil, status.Error(codes.Internal, "failed to get order")
	}

	var reasons []string
	limits := s.limits

	recent, err := s.repo.CountRecentOrdersByUser(ctx, s.db, riskrepo.CountRecentOrdersByUserParams{
		UserID:  order.UserID,
		OrderID: orderID,
	})
	if err != nil {
		return nil, s.internal("count recent orders", err)
	}
	if recent > limits.maxOrdersPer10Min {
		reasons = append(reasons, fmt.Sprintf("too many orders in 10 minutes: %d > %d", recent, limits.maxOrdersPer10Min))
	}

	dayVolume, err := s.repo.SumDayVolumeUSDCByUser(ctx, s.db, riskrepo.SumDayVolumeUSDCByUserParams{
		UserID:  order.UserID,
		OrderID: orderID,
	})
	if err != nil {
		return nil, s.internal("sum day volume", err)
	}
	// the checked order's own volume counts towards the daily limit
	total := numericToDecimal(dayVolume).Add(numericToDecimal(order.AmountInUsdc))
	if total.GreaterThan(limits.maxDayVolumeUSDC) {
		reasons = append(reasons, fmt.Sprintf("daily volume exceeded: %s > %s USDC", total, limits.maxDayVolumeUSDC))
	}

	rejected, err := s.repo.CountRejectedByUserToday(ctx, s.db, order.UserID)
	if err != nil {
		return nil, s.internal("count rejected orders", err)
	}
	if rejected > limits.maxRejectedPerDay {
		reasons = append(reasons, fmt.Sprintf("too many rejected orders in 24h: %d > %d", rejected, limits.maxRejectedPerDay))
	}

	monthVolume, err := s.repo.SumMonthVolumeUSDCByAddress(ctx, s.db, riskrepo.SumMonthVolumeUSDCByAddressParams{
		ClientAddress: order.ClientAddress,
		OrderID:       orderID,
	})
	if err != nil {
		return nil, s.internal("sum month volume", err)
	}
	addrTotal := numericToDecimal(monthVolume).Add(numericToDecimal(order.AmountInUsdc))
	if addrTotal.GreaterThan(limits.maxAddrMonthVolumeUSD) {
		reasons = append(reasons, fmt.Sprintf("address 30d volume exceeded: %s > %s USDC", addrTotal, limits.maxAddrMonthVolumeUSD))
	}

	// on-chain payment verification: only once a payment tx is recorded (skipped
	// in preflight, where the order has not been paid yet). This is the guard
	// against forged payment events - no real transfer, no approval.
	if order.PaymentTxHash != "" {
		reason, err := s.verifyPaymentOnChain(ctx, order)
		if err != nil {
			return nil, s.internal("verify payment on-chain", err)
		}
		if reason != "" {
			reasons = append(reasons, reason)
		}
	}

	approved := len(reasons) == 0
	s.logger.Info("risk check done",
		zap.String("orderID", req.OrderId),
		zap.Bool("approved", approved),
		zap.Bool("preflight", req.Preflight),
		zap.Strings("reasons", reasons),
	)

	resp := &checker.CheckResponse{
		Approved: approved,
		Reasons:  reasons,
		Service:  serviceName,
	}

	// preflight verdicts are advisory and never signed; the real approval signs
	// the canonical payload hash so the signer can verify it cryptographically
	if !req.Preflight {
		payloadHash, signature, err := approval.Build(s.signKey, approval.Order{
			OrderID:        order.ID.String(),
			UserID:         order.UserID.String(),
			Network:        string(order.Network),
			TokenIn:        order.TokenInAddress,
			TokenOut:       order.TokenOutAddress,
			AmountIn:       postgres.NumericToString(order.AmountIn),
			QuoteAmount:    postgres.NumericToString(order.QuoteAmount),
			PaymentAmount:  postgres.NumericToString(order.PaymentAmount),
			PayerAddress:   order.ClientAddress,
			PaymentAddress: order.PaymentAddress,
			PaymentTxHash:  order.PaymentTxHash,
		})
		if err != nil {
			return nil, s.internal("sign approval", err)
		}
		resp.PayloadHash = payloadHash
		resp.Signature = signature
		resp.SignedAt = time.Now().UTC().Format(time.RFC3339)
	}

	return resp, nil
}

func (s *RiskGRPC) internal(op string, err error) error {
	s.logger.Error("risk check failed", zap.String("op", op), zap.Error(err))
	return status.Errorf(codes.Internal, "%s failed", op)
}

func numericToDecimal(num pgtype.Numeric) decimal.Decimal {
	str := postgres.NumericToString(num)
	if str == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(str)
	if err != nil {
		return decimal.Zero
	}
	return d
}
