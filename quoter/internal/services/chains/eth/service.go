package eth

import (
	"context"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"go.uber.org/zap"
	uniswap3math "quoter/pkg/uniswap3-math"
)

func (s *service) GetQuote(ctx context.Context, tokenIn, tokenOut string, amountIn *big.Int, fee int32) (*big.Int, error) {
	params := IQuoterV2QuoteExactInputSingleParams{
		TokenIn:           s.transformAddress(tokenIn),
		TokenOut:          s.transformAddress(tokenOut),
		AmountIn:          amountIn,
		Fee:               big.NewInt(int64(fee)),
		SqrtPriceLimitX96: big.NewInt(0),
	}

	res, err := s.quoter.QuoteExactInputSingle(&bind.CallOpts{Context: ctx}, params)
	if err != nil {
		return nil, err
	}

	s.log.Debug("Quoted amount", zap.Any("unpacked", res))
	return res.AmountOut, nil
}

func (s *service) transformAddress(raw string) common.Address {
	if raw == "0x0000000000000000000000000000000000000000" {
		return common.HexToAddress(s.wethAddress)
	}
	return common.HexToAddress(raw)
}

func (s *service) PriceImpact(ctx context.Context, tokenIn, tokenOut string, decimals0, decimals1 int32, amountIn, amountOut *big.Int, fee int32) (string, error) {
	pool, err := uniswap3math.GetPoolByTokensAndFee(s.factoryCaller, s.transformAddress(tokenIn), s.transformAddress(tokenOut), big.NewInt(int64(fee)))
	if err != nil {
		return "", err
	}

	poolContract := bind.NewBoundContract(pool, uniswap3math.Uniswap3LPABI, s.client, s.client, s.client)
	var out []interface{}
	if err := poolContract.Call(&bind.CallOpts{Context: ctx}, &out, "slot0"); err != nil {
		return "", err
	}
	sqrtPriceX96Slot0 := out[0].(*big.Int)

	impact, err := uniswap3math.PriceImpact(
		s.transformAddress(tokenIn), s.transformAddress(tokenOut),
		decimals0, decimals1, amountIn, amountOut,
		sqrtPriceX96Slot0,
	)
	if err != nil {
		return "", err
	}

	return impact, nil
}
