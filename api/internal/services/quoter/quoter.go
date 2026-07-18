package quoter

import (
	"context"

	"api/internal/models"
	"api/internal/proto/quoter"
	"api/pkg/tokenamount"
	"go.uber.org/zap"
)

type QuoteCalculateData struct {
	Token0Address  string
	Token0Decimals int32
	Token1Address  string
	Token1Decimals int32
	AmountIn       *tokenamount.TokenAmount
	FeeTier        int32
	Network        models.RegisteredNetwork
}

type QuoteResult struct {
	AmountOut   *tokenamount.TokenAmount
	PriceImpact string
	Available   bool
}

type Service interface {
	CalculateQuote(ctx context.Context, data QuoteCalculateData) (QuoteResult, error)
}

type QuoteAndFeeCalculator struct {
	logger    *zap.Logger
	quoterRpc quoter.QuoterServiceClient
}

func NewService(logger *zap.Logger, quoterRpc quoter.QuoterServiceClient) *QuoteAndFeeCalculator {
	return &QuoteAndFeeCalculator{
		logger:    logger,
		quoterRpc: quoterRpc,
	}
}

func (s *QuoteAndFeeCalculator) CalculateQuote(ctx context.Context, data QuoteCalculateData) (QuoteResult, error) {
	if data.AmountIn.Raw().Sign() == -1 {
		return QuoteResult{}, ErrNegativeAmount
	}

	if data.AmountIn.Raw().Sign() == 0 {
		return QuoteResult{}, ErrInvalidAmount
	}

	response, err := s.quoterRpc.GetQuote(ctx, &quoter.QuoteRequest{
		InToken:     data.Token0Address,
		InDecimals:  data.Token0Decimals,
		OutToken:    data.Token1Address,
		OutDecimals: data.Token1Decimals,
		InAmount:    data.AmountIn.Raw().String(),
		FeeTier:     data.FeeTier,
		Network:     string(data.Network),
	})

	if err != nil {
		s.logger.Error("failed to get quote", zap.Error(err))
		return QuoteResult{}, models.ErrInternalServerTodo
	}
	out, err := tokenamount.NewTokenAmountFromStringUnits(response.OutAmount, int(data.Token1Decimals))
	if err != nil {
		s.logger.Error("failed to parse out amount", zap.Error(err), zap.String("out_amount", response.OutAmount))
		return QuoteResult{}, models.ErrInternalServerTodo
	}

	return QuoteResult{
		AmountOut:   out,
		PriceImpact: response.PriceImpact,
		Available:   response.Available,
	}, nil
}
