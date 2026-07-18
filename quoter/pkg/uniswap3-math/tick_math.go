package uniswap3math

import (
	"fmt"
	"math"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"

	"github.com/shopspring/decimal"
)

// TickMath in Go
// Based on: https://github.com/Uniswap/uniswap-v3-core/blob/e3589b19/contracts/libraries/TickMath.sol

// Tick bounds
// Source: https://github.com/Uniswap/uniswap-v3-core/blob/e3589b19/contracts/libraries/TickMath.sol#L9-L11

// Price ratio bounds constants
// Source: https://github.com/Uniswap/uniswap-v3-core/blob/e3589b19/contracts/libraries/TickMath.sol#L14-L16
var minSqrtRatioBytes = []byte{0x01, 0x00, 0x02, 0x76, 0xA3}
var maxSqrtRatioBytes = []byte{0xFF, 0xFD, 0x89, 0x63, 0xEF, 0xD1, 0xFC, 0x6A, 0x50, 0x64, 0x88, 0x49, 0x5D, 0x95, 0x1D, 0x52, 0x63, 0x98, 0x8D, 0x26}
var MIN_SQRT_RATIO, MAX_SQRT_RATIO *big.Int
var MAX_UINT_256, MAX_UINT_128 *big.Int

func init() {
	//	MIN_SQRT_RATIO = new(big.Int).SetBytes(minSqrtRatioBytes)
	//	MAX_SQRT_RATIO = new(big.Int).SetBytes(maxSqrtRatioBytes)
	//	MAX_UINT_256 = new(big.Int).Sub(new(big.Int).Exp(big.NewInt(2), big.NewInt(256), nil), big.NewInt(1))
	MAX_UINT_128 = new(big.Int).Sub(new(big.Int).Exp(big.NewInt(2), big.NewInt(128), nil), big.NewInt(1))
}

const (
	MinTick = -887272  // The minimum tick that can be used on any pool.
	MaxTick = -MinTick // The maximum tick that can be used on any pool.
)

var (
	Q32             = big.NewInt(1 << 32)
	MinSqrtRatio    = big.NewInt(4295128739)                                                          // The sqrt ratio corresponding to the minimum tick that could be used on any pool.
	MaxSqrtRatio, _ = new(big.Int).SetString("1461446703485210103287273052203988822378723970342", 10) // The sqrt ratio corresponding to the maximum tick that could be used on any pool.
)

func mulShift(val *big.Int, mulBy string) *big.Int {
	mulByBig, ok := new(big.Int).SetString(mulBy[2:], 16)
	if !ok {
		panic("invalid mulBy")
	}
	return new(big.Int).Rsh(new(big.Int).Mul(val, mulByBig), 128)
}

func GetSqrtRatioAtTickQ96(tick int) (*big.Int, error) {
	if tick < MinTick || tick > MaxTick {
		return nil, fmt.Errorf("invalid tick")
	}
	absTick := tick
	if tick < 0 {
		absTick = -tick
	}
	var ratio *big.Int
	if absTick&0x1 != 0 {
		ratio, _ = new(big.Int).SetString("fffcb933bd6fad37aa2d162d1a594001", 16)
	} else {
		ratio, _ = new(big.Int).SetString("100000000000000000000000000000000", 16)
	}
	if (absTick & 0x2) != 0 {
		ratio = mulShift(ratio, "0xfff97272373d413259a46990580e213a")
	}
	if (absTick & 0x4) != 0 {
		ratio = mulShift(ratio, "0xfff2e50f5f656932ef12357cf3c7fdcc")
	}
	if (absTick & 0x8) != 0 {
		ratio = mulShift(ratio, "0xffe5caca7e10e4e61c3624eaa0941cd0")
	}
	if (absTick & 0x10) != 0 {
		ratio = mulShift(ratio, "0xffcb9843d60f6159c9db58835c926644")
	}
	if (absTick & 0x20) != 0 {
		ratio = mulShift(ratio, "0xff973b41fa98c081472e6896dfb254c0")
	}
	if (absTick & 0x40) != 0 {
		ratio = mulShift(ratio, "0xff2ea16466c96a3843ec78b326b52861")
	}
	if (absTick & 0x80) != 0 {
		ratio = mulShift(ratio, "0xfe5dee046a99a2a811c461f1969c3053")
	}
	if (absTick & 0x100) != 0 {
		ratio = mulShift(ratio, "0xfcbe86c7900a88aedcffc83b479aa3a4")
	}
	if (absTick & 0x200) != 0 {
		ratio = mulShift(ratio, "0xf987a7253ac413176f2b074cf7815e54")
	}
	if (absTick & 0x400) != 0 {
		ratio = mulShift(ratio, "0xf3392b0822b70005940c7a398e4b70f3")
	}
	if (absTick & 0x800) != 0 {
		ratio = mulShift(ratio, "0xe7159475a2c29b7443b29c7fa6e889d9")
	}
	if (absTick & 0x1000) != 0 {
		ratio = mulShift(ratio, "0xd097f3bdfd2022b8845ad8f792aa5825")
	}
	if (absTick & 0x2000) != 0 {
		ratio = mulShift(ratio, "0xa9f746462d870fdf8a65dc1f90e061e5")
	}
	if (absTick & 0x4000) != 0 {
		ratio = mulShift(ratio, "0x70d869a156d2a1b890bb3df62baf32f7")
	}
	if (absTick & 0x8000) != 0 {
		ratio = mulShift(ratio, "0x31be135f97d08fd981231505542fcfa6")
	}
	if (absTick & 0x10000) != 0 {
		ratio = mulShift(ratio, "0x9aa508b5b7a84e1c677de54f3e99bc9")
	}
	if (absTick & 0x20000) != 0 {
		ratio = mulShift(ratio, "0x5d6af8dedb81196699c329225ee604")
	}
	if (absTick & 0x40000) != 0 {
		ratio = mulShift(ratio, "0x2216e584f5fa1ea926041bedfe98")
	}
	if (absTick & 0x80000) != 0 {
		ratio = mulShift(ratio, "0x48a170391f7dc42444e8fa2")
	}
	if tick > 0 {
		ratio = new(big.Int).Div(MaxUint256, ratio)
	}

	// back to Q96
	if new(big.Int).Rem(ratio, Q32).Cmp(Zero) > 0 {
		return new(big.Int).Add((new(big.Int).Div(ratio, Q32)), One), nil
	} else {
		return new(big.Int).Div(ratio, Q32), nil
	}
}

type Fraction struct {
	Numerator   *big.Int
	Denominator *big.Int
}

type Price struct {
	*Fraction
	baseDecimals  int32
	quoteDecimals int32
	Scalar        *Fraction // used to adjust the raw fraction w/r/t the decimals of the {base,quote}Token
}

func NewFraction(numerator, denominator *big.Int) *Fraction {
	return &Fraction{
		Numerator:   numerator,
		Denominator: denominator,
	}
}

// Multiply multiplies two fractions
func (f *Fraction) Multiply(other *Fraction) *Fraction {
	return NewFraction(new(big.Int).Mul(f.Numerator, other.Numerator), new(big.Int).Mul(f.Denominator, other.Denominator))
}
func (f *Fraction) ToSignificant(significantDigits int32) string {
	return roundToSignificantFigures(f, significantDigits).String()

}

var (
	oneInt = big.NewInt(1)
	twoInt = big.NewInt(2)
	tenInt = big.NewInt(10)
)

func roundToSignificantFigures(f *Fraction, figures int32) decimal.Decimal {
	if figures <= 0 {
		return decimal.Zero
	}
	d := decimal.NewFromBigInt(f.Numerator, 0).Div(decimal.NewFromBigInt(f.Denominator, 0))
	twoMant := d.Mul(decimal.NewFromFloat(math.Pow10(decimal.DivisionPrecision))).BigInt()
	twoMant.Abs(twoMant)
	twoMant.Mul(twoMant, twoInt)
	upper := big.NewInt(int64(figures))
	upper.Exp(tenInt, upper, nil)
	upper.Mul(upper, twoInt)
	upper.Sub(upper, oneInt)
	m := int64(0)
	for twoMant.Cmp(upper) >= 0 {
		upper.Mul(upper, tenInt)
		m++
	}
	if int64(d.Exponent())+m > int64(math.MaxInt32) {
		panic(fmt.Sprintf("exponent %d overflows an int32", int64(d.Exponent())+m))
	}
	return d.Round(-d.Exponent() - int32(m))
}

func (p *Price) Multiply(other *Price) (*Price, error) {

	fraction := p.Fraction.Multiply(other.Fraction)
	return NewPrice(p.baseDecimals, other.quoteDecimals, fraction.Denominator, fraction.Numerator), nil
}

func NewPrice(baseDecimals, quoteDecimals int32, denominator, numerator *big.Int) *Price {
	return &Price{
		Fraction: NewFraction(numerator, denominator),
		Scalar: NewFraction(
			new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(baseDecimals)), nil),
			new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(quoteDecimals)), nil)),
	}
}

func (p *Price) adjustedForDecimals() *Fraction {
	return p.Fraction.Multiply(p.Scalar)
}

func (p *Price) ToSignificant(significantDigits int32) string {
	return p.adjustedForDecimals().ToSignificant(significantDigits)
}

func PriceAtTick(baseAddress, quoteAddress common.Address, baseDecimals, quoteDecimals int32, tick int64) (string, error) {
	sqrtRatioX96, err := GetSqrtRatioAtTickQ96(int(tick))
	if err != nil {
		return "", err
	}
	ratioX192 := new(big.Int).Mul(sqrtRatioX96, sqrtRatioX96)

	sorted := strings.ToLower(baseAddress.Hex()) < strings.ToLower(quoteAddress.Hex())
	if sorted {
		return NewPrice(baseDecimals, quoteDecimals, Q192, ratioX192).ToSignificant(9), nil
	}
	return NewPrice(baseDecimals, quoteDecimals, ratioX192, Q192).ToSignificant(9), nil
}

func PriceAtSqrtX96(baseAddress, quoteAddress common.Address, baseDecimals, quoteDecimals int32, sqrtPriceX96 *big.Int) string {
	ratioX192 := new(big.Int).Mul(sqrtPriceX96, sqrtPriceX96)

	sorted := strings.ToLower(baseAddress.Hex()) < strings.ToLower(quoteAddress.Hex())
	if sorted {
		return NewPrice(baseDecimals, quoteDecimals, Q192, ratioX192).ToSignificant(9)
	}
	return NewPrice(baseDecimals, quoteDecimals, ratioX192, Q192).ToSignificant(9)
}

func PriceImpact(tokenIn, tokenOut common.Address, decIn, decOut int32, amountIn, amountOut, sqrtPriceX96 *big.Int) (string, error) {
	if amountIn == nil || amountIn.Sign() <= 0 {
		return "", fmt.Errorf("amountIn must be > 0")
	}
	if amountOut == nil || amountOut.Sign() < 0 {
		return "", fmt.Errorf("amountOut must be >= 0")
	}

	spot, err := decimal.NewFromString(PriceAtSqrtX96(tokenIn, tokenOut, decIn, decOut, sqrtPriceX96))
	if err != nil {
		return "", fmt.Errorf("parse spot price: %w", err)
	}
	if spot.IsZero() {
		return "", fmt.Errorf("spot price is zero")
	}

	exec, err := decimal.NewFromString(NewPrice(decIn, decOut, amountIn, amountOut).ToSignificant(9))
	if err != nil {
		return "", fmt.Errorf("parse execution price: %w", err)
	}

	impact := spot.Sub(exec).Div(spot).Mul(decimal.NewFromInt(100))
	return impact.StringFixed(4), nil
}

var feeLevelToTickSpacing = map[uint]uint{
	500:   10,
	3000:  60,
	10000: 200,
}
