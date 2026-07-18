package exchange

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"api/internal/models"
	"api/internal/repo/gen/exchange"
	"api/internal/services/quoter"
	"api/pkg/tokenamount"
	"api/pkg/utils/ptr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type Service interface {
	ListAvailableTokens(ctx context.Context, network *models.RegisteredNetwork) ([]exchange.Token, error)
	ListAvailableExchanges(ctx context.Context, token string, network models.RegisteredNetwork) ([]exchange.ListAvailableExchangesRow, error)
	GetQuote(ctx context.Context, tokenIn, tokenOut, amountIn string, network models.RegisteredNetwork) (CalculatedQuote, error)
}
type service struct {
	db     *pgxpool.Pool
	logger *zap.Logger

	usdcAddresses map[models.RegisteredNetwork]string

	exchangeRepo exchange.Querier
	feeService   quoter.FeeCalculator
	quoter       quoter.Service
}

func NewService(
	db *pgxpool.Pool,
	logger *zap.Logger,
	exchangeRepo exchange.Querier,
	feeService quoter.FeeCalculator,
	quoter quoter.Service,
	usdcAddresses map[models.RegisteredNetwork]string,
) Service {
	return &service{
		db:            db,
		logger:        logger,
		exchangeRepo:  exchangeRepo,
		feeService:    feeService,
		quoter:        quoter,
		usdcAddresses: usdcAddresses,
	}
}

func (s *service) ListAvailableTokens(ctx context.Context, network *models.RegisteredNetwork) ([]exchange.Token, error) {
	nullNetwork := exchange.NullNetworks{
		Networks: exchange.Networks(ptr.ExtractPointerOrDefault(network)),
		Valid:    network != nil,
	}

	tokens, err := s.exchangeRepo.ListAvailableTokens(ctx, s.db, nullNetwork)

	if err != nil {
		s.logger.Error("failed to list available tokens", zap.Error(err))
		return nil, models.ErrInternalServer
	}

	return tokens, nil
}

func (s *service) ListAvailableExchanges(ctx context.Context, token string, network models.RegisteredNetwork) ([]exchange.ListAvailableExchangesRow, error) {
	exchanges, err := s.exchangeRepo.ListAvailableExchanges(ctx, s.db, exchange.ListAvailableExchangesParams{
		Address: token,
		Network: exchange.Networks(network),
	})
	if err != nil {
		s.logger.Error("failed to list available exchanges", zap.Error(err))
		return nil, models.ErrInternalServer
	}

	return exchanges, nil
}

func (s *service) GetQuote(ctx context.Context, tokenIn, tokenOut, amountIn string, network models.RegisteredNetwork) (CalculatedQuote, error) {
	var result CalculatedQuote

	swap, err := s.exchangeRepo.GetExchangeInfoByAddresses(ctx, s.db, exchange.GetExchangeInfoByAddressesParams{
		Address:   tokenIn,
		Address_2: tokenOut,
		Network:   exchange.Networks(network),
	})

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CalculatedQuote{}, ErrExchangeNotRegistered
		}
		s.logger.Error("failed to get quote", zap.Error(err))
		return CalculatedQuote{}, models.ErrInternalServer
	}

	usdcSwap, err := s.getUsdcSwap(ctx, tokenIn, network)
	if err != nil {
		return CalculatedQuote{}, err
	}

	f64Comission, _ := swap.CommissionPercent.Float64Value()
	f64Fixed, _ := swap.CommissionFixedUsdc.Float64Value()

	swapFee, err := s.calculateSwapFee(ctx,
		swap.Token0address, swap.Token0decimals,
		usdcSwap.UsdcAddress, usdcSwap.UsdcDecimals,
		usdcSwap.FeeTier, amountIn, network,
		fmt.Sprintf("%.2f", f64Comission.Float64), fmt.Sprintf("%.6f", f64Fixed.Float64),
	)
	if err != nil {
		return CalculatedQuote{}, err
	}

	result.ExchangeDirectionID = swap.ExchangeDirectionID
	result.TotalFeeAmount = swapFee.TotalFee.DeepCopy()
	result.PercentFeeAmount = swapFee.PercentFeeAmount.DeepCopy()
	result.FixedFeeUSDCAmount = swapFee.FixedFeeUSDCAmount.DeepCopy()
	result.FixedFeeAmount = swapFee.FixedFeeAmount.DeepCopy()

	result.PercentFee = swapFee.PercentFee
	result.FixedFee = swapFee.FixedFee

	totalAmountIn, err := tokenamount.NewTokenAmountFromString(amountIn, int(swap.Token0decimals))
	if err != nil {
		s.logger.Error("failed to parse amount", zap.Error(err))
		return CalculatedQuote{}, ErrBadAmount
	}

	realSwapAmount := totalAmountIn.DeepCopy()
	realSwapAmount.Sub(swapFee.TotalFee.Raw())

	result.RealSwapAmount = realSwapAmount.DeepCopy()

	quote, err := s.quoter.CalculateQuote(ctx, quoter.QuoteCalculateData{
		Token0Address:  swap.Token0address,
		Token0Decimals: swap.Token0decimals,
		Token1Address:  swap.Token1address,
		Token1Decimals: swap.Token1decimals,
		AmountIn:       realSwapAmount,
		FeeTier:        swap.FeeTier,
		Network:        network,
	})
	if err != nil {
		if errors.Is(err, quoter.ErrNegativeAmount) {
			s.logger.Debug("too low amount after fee calculation", zap.String("amount", amountIn), zap.String("fee", swapFee.TotalFee.String()), zap.Any("realSwapAmount", realSwapAmount.String()))
			return CalculatedQuote{}, ErrAmountTooLow
		}
		s.logger.Error("failed to calculate quote", zap.Error(err))
		return CalculatedQuote{}, models.ErrInternalServer
	}

	result.ResultAmount = quote.AmountOut.DeepCopy()
	result.PriceImpact = quote.PriceImpact
	result.Available = quote.Available // false if no uniswap3 pool for this pair

	if usdcIn, err := s.usdcRepresentation(ctx, swap.Token0address, swap.Token0decimals, totalAmountIn, network); err != nil {
		s.logger.Warn("failed to get USDC representation for amount in", zap.Error(err), zap.String("token", swap.Token0address))
	} else {
		result.AmountInUSDC = usdcIn
	}

	if usdcOut, err := s.usdcRepresentation(ctx, swap.Token1address, swap.Token1decimals, result.ResultAmount, network); err != nil {
		s.logger.Warn("failed to get USDC representation for amount out", zap.Error(err), zap.String("token", swap.Token1address))
	} else {
		result.AmountOutUSDC = usdcOut
	}

	result.TotalFeeAmountUSDC = usdcProRata(result.AmountInUSDC, swapFee.TotalFee, totalAmountIn)
	result.PercentFeeAmountUSDC = usdcProRata(result.AmountInUSDC, swapFee.PercentFeeAmount, totalAmountIn)

	return result, nil
}

func usdcProRata(totalUSDC, part, total *tokenamount.TokenAmount) *tokenamount.TokenAmount {
	if totalUSDC == nil || part == nil || total == nil || total.IsZero() {
		return nil
	}

	raw := new(big.Int).Mul(totalUSDC.Raw(), part.Raw())
	raw.Quo(raw, total.Raw())
	return tokenamount.NewTokenAmountFromRaw(raw, totalUSDC.Decimals())
}

// represent in usdc
func (s *service) usdcRepresentation(ctx context.Context, tokenAddress string, tokenDecimals int32, amount *tokenamount.TokenAmount, network models.RegisteredNetwork) (*tokenamount.TokenAmount, error) {
	if amount == nil {
		return nil, nil
	}

	if strings.EqualFold(tokenAddress, s.usdcAddresses[network]) {
		return amount.DeepCopy(), nil
	}

	usdcSwap, err := s.getUsdcSwap(ctx, tokenAddress, network)
	if err != nil {
		return nil, err
	}

	quote, err := s.quoter.CalculateQuote(ctx, quoter.QuoteCalculateData{
		Token0Address:  tokenAddress,
		Token0Decimals: tokenDecimals,
		Token1Address:  usdcSwap.UsdcAddress,
		Token1Decimals: usdcSwap.UsdcDecimals,
		AmountIn:       amount,
		FeeTier:        usdcSwap.FeeTier,
		Network:        network,
	})
	if err != nil {
		return nil, err
	}
	if !quote.Available {
		return nil, ErrCannotGetUSDCRate
	}

	return quote.AmountOut, nil
}

func (s *service) calculateSwapFee(
	ctx context.Context,
	token0Address string, token0Decimals int32,
	usdcAddress string, usdcDecimals int32,
	feeTier int32, amountIn string,
	network models.RegisteredNetwork,
	feePercent, feeFixedUSDC string,
) (quoter.FeeCalculateResult, error) {
	amount, err := tokenamount.NewTokenAmountFromString(amountIn, int(token0Decimals))
	if err != nil {
		s.logger.Error("failed to parse amount", zap.Error(err))
		return quoter.FeeCalculateResult{}, ErrBadAmount
	}

	swapFee, err := s.feeService.CalculateFees(ctx, quoter.FeeCalculateData{
		UsdcAddress:  usdcAddress,
		UsdcDecimals: usdcDecimals,
		InAddress:    token0Address,
		InDecimals:   token0Decimals,
		AmountIn:     amount,
		FeeTier:      feeTier,
		Network:      network,
		FeePercent:   feePercent,
		FeeFixedUSDC: feeFixedUSDC,
	})

	if err != nil {
		if errors.Is(err, quoter.ErrCannotGetExchangeRate) {
			s.logger.Warn("no uniswap3 USDC/inToken pair pool to calculate fee", zap.String("network", string(network)), zap.String("inToken", token0Address))
			return quoter.FeeCalculateResult{}, err
		}
		s.logger.Error("failed to calculate fees", zap.Error(err))
		return quoter.FeeCalculateResult{}, models.ErrInternalServer
	}

	return swapFee, nil
}

func (s *service) getUsdcSwap(ctx context.Context, to string, network models.RegisteredNetwork) (UsdcSwap, error) {
	usdc, err := s.exchangeRepo.GetExchangeInfoByAddresses(ctx, s.db, exchange.GetExchangeInfoByAddressesParams{
		Address:   s.usdcAddresses[network],
		Address_2: to,
		Network:   exchange.Networks(network),
	})

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.logger.Warn("usdc swap not registered for this network in db", zap.String("network", string(network)), zap.String("to", to))
		} else {
			s.logger.Error("failed to get token info", zap.Error(err))
		}
		return UsdcSwap{}, models.ErrInternalServer
	}
	return UsdcSwap{
		UsdcAddress:    usdc.Token0address, // first address always USDC, lookup for USDC/in pair in db
		UsdcDecimals:   usdc.Token0decimals,
		Token1address:  usdc.Token1address,
		Token1decimals: usdc.Token1decimals,
		FeeTier:        usdc.FeeTier,
	}, nil
}
