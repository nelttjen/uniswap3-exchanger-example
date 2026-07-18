package uniswap3math

import (
	"math/big"

	"github.com/shopspring/decimal"
)

// Liquidity Amounts for Uniswap V3
// Source: https://github.com/Uniswap/uniswap-v3-periphery/blob/b55e7e81/contracts/libraries/LiquidityAmounts.sol

// GetAmount0ForLiquidity as implemented on-chain expecting to work with Q96 integers for price ratios
func GetAmount0ForLiquidity(sqrtRatioAX96, sqrtRatioBX96, liquidity *big.Int) *big.Int {
	if sqrtRatioAX96.Cmp(sqrtRatioBX96) == 1 {
		sqrtRatioAX96, sqrtRatioBX96 = sqrtRatioBX96, sqrtRatioAX96
	}

	a := new(big.Int).Lsh(liquidity, RESOLUTION)
	b := new(big.Int).Sub(sqrtRatioBX96, sqrtRatioAX96)
	c := MulDiv(a, b, sqrtRatioBX96)
	return new(big.Int).Div(c, sqrtRatioAX96)
}

// GetAmount1ForLiquidity as implemented on-chain expecting to work with Q96 integers for price ratios
func GetAmount1ForLiquidity(sqrtRatioAX96, sqrtRatioBX96, liquidity *big.Int) *big.Int {
	if sqrtRatioAX96.Cmp(sqrtRatioBX96) == 1 {
		sqrtRatioAX96, sqrtRatioBX96 = sqrtRatioBX96, sqrtRatioAX96
	}

	b := new(big.Int).Sub(sqrtRatioBX96, sqrtRatioAX96)
	return MulDiv(liquidity, b, Q96)
}

func GetLiquidityAmountsAtTick(tick, tLower, tUpper, liquidity *big.Int) (amount0, amount1 *big.Int) {
	ratioA, _ := GetSqrtRatioAtTickQ96(int(tLower.Int64()))
	ratioX, _ := GetSqrtRatioAtTickQ96(int(tick.Int64()))
	ratioB, _ := GetSqrtRatioAtTickQ96(int(tUpper.Int64()))
	if ratioA.Cmp(ratioB) == 1 {
		ratioA, ratioB = ratioB, ratioA
	}

	if ratioX.Cmp(ratioA) <= 0 {
		amount0 = GetAmount0ForLiquidity(ratioA, ratioB, liquidity)
		amount1 = big.NewInt(0)
	} else if ratioX.Cmp(ratioB) < 0 {
		amount0 = GetAmount0ForLiquidity(ratioX, ratioB, liquidity)
		amount1 = GetAmount1ForLiquidity(ratioA, ratioX, liquidity)
	} else {
		amount0 = big.NewInt(0)
		amount1 = GetAmount1ForLiquidity(ratioA, ratioB, liquidity)
	}
	return
}

func GetParsedLiquidityAmountsAtTick(
	tick, tLower, tUpper, liquidity *big.Int,
	baseIsAsset0 bool,
	decAsset0 int32,
	decAsset1 int32,
) (baseAmount, quoteAmount decimal.Decimal) {
	rawA0, rawA1 := GetLiquidityAmountsAtTick(tick, tLower, tUpper, liquidity)

	quoteAmount = decimal.NewFromBigInt(rawA0, -decAsset0)
	baseAmount = decimal.NewFromBigInt(rawA1, -decAsset1)
	if baseIsAsset0 {
		quoteAmount, baseAmount = baseAmount, quoteAmount
	}
	return
}

func GetFeeGrowth(growth0, growth1, liquidity *big.Int) (feeA0, feeA1 *big.Int) {
	feeA0, feeA1 = MulDiv(growth0, liquidity, Q128), MulDiv(growth1, liquidity, Q128)
	return
}

func GetParsedFeeGrowth(
	growth0, growth1, liquidity *big.Int,
	baseIsAsset0 bool,
	decAsset0 int32,
	decAsset1 int32,
) (baseAmount, quoteAmount decimal.Decimal) {
	a0, a1 := GetFeeGrowth(growth0, growth1, liquidity)

	if baseIsAsset0 {
		quoteAmount = decimal.NewFromBigInt(a1, -decAsset1)
		baseAmount = decimal.NewFromBigInt(a0, -decAsset0)
	} else {
		quoteAmount = decimal.NewFromBigInt(a0, -decAsset0)
		baseAmount = decimal.NewFromBigInt(a1, -decAsset1)
	}
	return
}

func MulDiv(a, b, denominator *big.Int) *big.Int {
	N := decimal.NewFromBigInt(new(big.Int).Mul(a, b), 0)
	D := decimal.NewFromBigInt(denominator, 0)
	R := N.Div(D).Floor()
	return R.BigInt()
}

func EncodePriceSqrt(reserve0, reserve1 *big.Int) *big.Int {
	r1 := new(big.Float).SetRat(new(big.Rat).SetFrac(reserve1, reserve0))
	r2 := new(big.Float).Sqrt(r1)
	r3 := new(big.Float).Mul(r2, new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(2), big.NewInt(96), nil)))
	priceSqrt, _ := r3.Int(nil)
	return priceSqrt
}
