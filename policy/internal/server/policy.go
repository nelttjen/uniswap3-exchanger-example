package server

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"policy/internal/config"
	"policy/internal/proto/checker"
	"policy/internal/proto/quoter"
	policyrepo "policy/internal/repo/gen/policy"
	"policy/pkg/approval"
	"policy/pkg/tokenamount"
	"policy/pkg/utils/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const serviceName = "policy"

type policyLimits struct {
	allowedNetworks    []string
	minOrderUSDC       decimal.Decimal
	maxOrderUSDC       decimal.Decimal
	maxSlippagePercent decimal.Decimal
	usdcAddresses      map[string]string
}

type PolicyGRPC struct {
	checker.UnimplementedCheckServiceServer

	logger  *zap.Logger
	db      *pgxpool.Pool
	repo    policyrepo.Querier
	quoter  quoter.QuoterServiceClient
	limits  policyLimits
	signKey ed25519.PrivateKey
}

func NewPolicyGRPC(logger *zap.Logger, db *pgxpool.Pool, repo policyrepo.Querier, quoterClient quoter.QuoterServiceClient, cfg config.Config, signKey ed25519.PrivateKey) *PolicyGRPC {
	return &PolicyGRPC{
		logger:  logger,
		db:      db,
		repo:    repo,
		quoter:  quoterClient,
		signKey: signKey,
		limits: policyLimits{
			allowedNetworks:    cfg.Policy.AllowedNetworks,
			minOrderUSDC:       decimal.NewFromFloat(cfg.Policy.MinOrderUSDC),
			maxOrderUSDC:       decimal.NewFromFloat(cfg.Policy.MaxOrderUSDC),
			maxSlippagePercent: decimal.NewFromFloat(cfg.Policy.MaxSlippagePercent),
			usdcAddresses:      cfg.Policy.USDCAddresses,
		},
	}
}

func (s *PolicyGRPC) Health(ctx context.Context, _ *checker.CheckerEmpty) (*checker.CheckerEmpty, error) {
	return &checker.CheckerEmpty{}, nil
}

func (s *PolicyGRPC) Check(ctx context.Context, req *checker.CheckRequest) (*checker.CheckResponse, error) {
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
	network := string(order.Network)

	if !slices.Contains(s.limits.allowedNetworks, network) {
		reasons = append(reasons, fmt.Sprintf("network is not allowed: %s", network))
	}

	blacklisted, err := s.repo.IsWalletBlacklisted(ctx, s.db, policyrepo.IsWalletBlacklistedParams{
		Address: order.ClientAddress,
		Network: policyrepo.NullNetworks{Networks: order.Network, Valid: true},
	})
	if err != nil {
		s.logger.Error("blacklist check failed", zap.Error(err), zap.String("orderID", req.OrderId))
		return nil, status.Error(codes.Internal, "blacklist check failed")
	}
	if blacklisted {
		reasons = append(reasons, "payer address is blacklisted")
	}

	amountIn, err := tokenamount.NewTokenAmountFromString(postgres.NumericToString(order.AmountIn), int(order.TokenInDecimals))
	if err != nil {
		s.logger.Error("invalid amount_in on order", zap.Error(err), zap.String("orderID", req.OrderId))
		return nil, status.Error(codes.Internal, "invalid amount_in on order")
	}

	reasons = append(reasons, s.checkOrderSizeUSD(ctx, order, amountIn)...)
	reasons = append(reasons, s.checkSwapQuote(ctx, order, amountIn)...)

	approved := len(reasons) == 0
	s.logger.Info("policy check done",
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

	// preflight verdicts are advisory and never signed, the real approval signs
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
			s.logger.Error("failed to sign approval", zap.Error(err), zap.String("orderID", req.OrderId))
			return nil, status.Error(codes.Internal, "failed to sign approval")
		}
		resp.PayloadHash = payloadHash
		resp.Signature = signature
		resp.SignedAt = time.Now().UTC().Format(time.RFC3339)
	}

	return resp, nil
}

func (s *PolicyGRPC) checkOrderSizeUSD(ctx context.Context, order policyrepo.GetOrderForCheckRow, amountIn *tokenamount.TokenAmount) []string {
	network := string(order.Network)

	usd, ok := s.priceOrderUSD(ctx, order, amountIn, network)
	if !ok {
		usd = numericToDecimal(order.AmountInUsdc)
		if usd.IsZero() {
			return []string{"cannot price the order in USD: quoter unavailable and no USD snapshot on the order"}
		}
		s.logger.Warn("quoter unavailable, using order USD snapshot",
			zap.String("orderID", order.ID.String()), zap.String("usd", usd.String()))
	}

	var reasons []string
	if usd.LessThan(s.limits.minOrderUSDC) {
		reasons = append(reasons, fmt.Sprintf("order size below minimum: %s < %s USDC", usd, s.limits.minOrderUSDC))
	}
	if usd.GreaterThan(s.limits.maxOrderUSDC) {
		reasons = append(reasons, fmt.Sprintf("order size above maximum: %s > %s USDC", usd, s.limits.maxOrderUSDC))
	}
	return reasons
}

func (s *PolicyGRPC) priceOrderUSD(ctx context.Context, order policyrepo.GetOrderForCheckRow, amountIn *tokenamount.TokenAmount, network string) (decimal.Decimal, bool) {
	usdcAddress, ok := s.limits.usdcAddresses[network]
	if !ok {
		return decimal.Zero, false
	}

	if strings.EqualFold(order.TokenInAddress, usdcAddress) {
		return decimal.RequireFromString(amountIn.String()), true
	}

	pair, err := s.repo.GetUsdcPairInfo(ctx, s.db, policyrepo.GetUsdcPairInfoParams{
		UsdcAddress:  usdcAddress,
		TokenAddress: order.TokenInAddress,
		Network:      order.Network,
	})
	if err != nil {
		s.logger.Warn("no USDC pool to price the order", zap.Error(err), zap.String("token", order.TokenInAddress))
		return decimal.Zero, false
	}

	resp, err := s.quoter.GetQuote(ctx, &quoter.QuoteRequest{
		InToken:     order.TokenInAddress,
		InDecimals:  order.TokenInDecimals,
		OutToken:    usdcAddress,
		OutDecimals: pair.UsdcDecimals,
		InAmount:    amountIn.Raw().String(),
		FeeTier:     pair.FeeTier,
		Network:     network,
	})
	if err != nil || !resp.Available {
		s.logger.Warn("quoter failed to price the order in USDC", zap.Error(err), zap.String("orderID", order.ID.String()))
		return decimal.Zero, false
	}

	usdAmount, err := tokenamount.NewTokenAmountFromStringUnits(resp.OutAmount, int(pair.UsdcDecimals))
	if err != nil {
		return decimal.Zero, false
	}
	return decimal.RequireFromString(usdAmount.String()), true
}

func (s *PolicyGRPC) checkSwapQuote(ctx context.Context, order policyrepo.GetOrderForCheckRow, amountIn *tokenamount.TokenAmount) []string {
	resp, err := s.quoter.GetQuote(ctx, &quoter.QuoteRequest{
		InToken:     order.TokenInAddress,
		InDecimals:  order.TokenInDecimals,
		OutToken:    order.TokenOutAddress,
		OutDecimals: order.TokenOutDecimals,
		InAmount:    amountIn.Raw().String(),
		FeeTier:     order.FeeTier,
		Network:     string(order.Network),
	})
	if err != nil {
		s.logger.Error("quoter unavailable for swap quote", zap.Error(err), zap.String("orderID", order.ID.String()))
		return []string{"cannot verify swap liquidity: quoter unavailable"}
	}
	if !resp.Available {
		return []string{"no uniswap liquidity for the pair"}
	}

	impact, err := decimal.NewFromString(resp.PriceImpact)
	if err != nil {
		s.logger.Error("invalid price impact from quoter", zap.String("priceImpact", resp.PriceImpact))
		return []string{"cannot parse price impact from quoter"}
	}
	if impact.Abs().GreaterThan(s.limits.maxSlippagePercent) {
		return []string{fmt.Sprintf("slippage too high: %s%% > %s%%", impact.Abs(), s.limits.maxSlippagePercent)}
	}

	return nil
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
