package quoter

import (
	"context"
	"math/big"

	"api/internal/models"
	"api/internal/proto/quoter"
	"api/pkg/tokenamount"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

type FeeCalculateData struct {
	UsdcAddress  string
	UsdcDecimals int32
	InAddress    string
	InDecimals   int32
	AmountIn     *tokenamount.TokenAmount
	FeeTier      int32
	Network      models.RegisteredNetwork

	FeePercent   string
	FeeFixedUSDC string
}

type FeeCalculateResult struct {
	TotalFee *tokenamount.TokenAmount

	PercentFee       string
	PercentFeeAmount *tokenamount.TokenAmount

	FixedFee           string
	FixedFeeUSDCAmount *tokenamount.TokenAmount
	FixedFeeAmount     *tokenamount.TokenAmount
}

type FeeCalculator interface {
	CalculateFees(ctx context.Context, data FeeCalculateData) (FeeCalculateResult, error)
}

func (s *QuoteAndFeeCalculator) CalculateFees(ctx context.Context, data FeeCalculateData) (FeeCalculateResult, error) {
	result := FeeCalculateResult{
		TotalFee:   tokenamount.NewTokenAmount(int(data.InDecimals)),
		PercentFee: data.FeePercent,
		FixedFee:   data.FeeFixedUSDC,
	}

	// calc percent fee (no need to call grpc)
	fee, err := decimal.NewFromString(data.FeePercent)
	if err != nil {
		s.logger.Error("failed to parse fee percent", zap.Error(err), zap.String("fee_percent", data.FeePercent))
		return FeeCalculateResult{}, models.ErrInternalServer
	}
	percentFee := decimal.NewFromBigInt(data.AmountIn.Raw(), 0).Mul(fee).Div(decimal.NewFromInt(100))
	result.TotalFee.Add(percentFee.BigInt())
	result.PercentFeeAmount = tokenamount.NewTokenAmountFromRaw(percentFee.BigInt(), int(data.InDecimals))

	// calc fixed fee in usdc (need to call grpc)
	usdcFee, err := tokenamount.NewTokenAmountFromString(data.FeeFixedUSDC, int(data.UsdcDecimals))
	if err != nil {
		s.logger.Error("failed to parse fee fixed usdc", zap.Error(err), zap.String("fee_fixed_usdc", data.FeeFixedUSDC))
		return FeeCalculateResult{}, models.ErrInternalServer
	}

	// checks correct amount
	sign := usdcFee.Raw().Sign()
	if sign == 0 { // no need to add calculate fee for 0 usdc fee
		return result, nil
	}
	if sign == -1 {
		s.logger.Error("fee fixed usdc is negative", zap.String("fee_fixed_usdc", data.FeeFixedUSDC))
		return FeeCalculateResult{}, models.ErrInternalServer
	}
	result.FixedFeeUSDCAmount = usdcFee.DeepCopy()

	usdc, _ := tokenamount.NewTokenAmountFromString("1", int(data.UsdcDecimals))
	usdc = usdc.SetName("USDC").SetAddress(data.UsdcAddress)

	if usdc.Address() == data.InAddress { // if swap from usdc, it's 1:1 cause native fee token
		result.TotalFee.Add(usdcFee.Raw())
		return result, nil
	}

	response, err := s.quoterRpc.GetQuote(ctx, &quoter.QuoteRequest{
		InToken:     data.UsdcAddress,
		InDecimals:  data.UsdcDecimals,
		OutToken:    data.InAddress,
		OutDecimals: data.InDecimals,
		InAmount:    usdc.Raw().String(),
		FeeTier:     data.FeeTier,
		Network:     string(data.Network),
	})

	if err != nil {
		s.logger.Error("failed to get quote", zap.Error(err))
		return FeeCalculateResult{}, models.ErrInternalServerTodo
	}

	if !response.Available {
		return FeeCalculateResult{}, ErrCannotGetExchangeRate
	}

	outAmountFrom1USDC, err := tokenamount.NewTokenAmountFromStringUnits(response.OutAmount, int(data.InDecimals))

	if err != nil {
		s.logger.Error("failed to parse out amount from 1 usdc", zap.Error(err))
		return FeeCalculateResult{}, models.ErrInternalServer
	}

	fixedFee := new(big.Int).Mul(usdcFee.Raw(), outAmountFrom1USDC.Raw())
	fixedFee.Quo(fixedFee, usdc.Raw())
	result.TotalFee.Add(fixedFee)
	result.FixedFeeAmount = tokenamount.NewTokenAmountFromRaw(fixedFee, int(data.InDecimals))

	return result, nil
}
