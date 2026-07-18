package exchange

import (
	"api/pkg/tokenamount"
)

type CalculatedQuote struct {
	ExchangeDirectionID int32
	RealSwapAmount      *tokenamount.TokenAmount
	ResultAmount        *tokenamount.TokenAmount
	PriceImpact         string
	Available           bool

	AmountInUSDC  *tokenamount.TokenAmount
	AmountOutUSDC *tokenamount.TokenAmount

	TotalFeeAmount     *tokenamount.TokenAmount
	TotalFeeAmountUSDC *tokenamount.TokenAmount

	PercentFee           string
	PercentFeeAmount     *tokenamount.TokenAmount
	PercentFeeAmountUSDC *tokenamount.TokenAmount

	FixedFee           string
	FixedFeeUSDCAmount *tokenamount.TokenAmount
	FixedFeeAmount     *tokenamount.TokenAmount
}

type UsdcSwap struct {
	UsdcAddress    string
	UsdcDecimals   int32
	Token1address  string
	Token1decimals int32
	FeeTier        int32
}
