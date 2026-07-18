package dto

import (
	"fmt"

	"api/internal/repo/gen/exchange"
)

type AvailableToken struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Network string `json:"network"`
}

func AvailableTokenList(tokens []exchange.Token) []AvailableToken {
	result := make([]AvailableToken, 0, len(tokens))
	for _, token := range tokens {
		result = append(result, AvailableToken{
			Name:    token.Name,
			Address: token.Address,
			Network: string(token.Network),
		})
	}
	return result
}

type AvailableExchange struct {
	TokenFrom     string `json:"token_from"`
	TokenFromName string `json:"token_from_name"`
	TokenTo       string `json:"token_to"`
	TokenToName   string `json:"token_to_name"`
	Network       string `json:"network"`

	FeePercent   string `json:"fee_percent"`
	FeeFixedUsdc string `json:"fee_fixed_usdc"`
}

func AvailableExchangeList(rows []exchange.ListAvailableExchangesRow, network string) []AvailableExchange {
	result := make([]AvailableExchange, 0, len(rows))

	for _, item := range rows {
		fee, _ := item.CommissionPercent.Float64Value()
		fixedFee, _ := item.CommissionFixedUsdc.Float64Value()

		result = append(result, AvailableExchange{
			TokenFrom:     item.Token0address,
			TokenFromName: item.Token0symbol,
			TokenTo:       item.Token1address,
			TokenToName:   item.Token1symbol,
			Network:       network,
			FeePercent:    fmt.Sprintf("%.2f", fee.Float64),
			FeeFixedUsdc:  fmt.Sprintf("%.6f", fixedFee.Float64),
		})
	}

	return result
}

type QuoteResponse struct {
	ResultAmount string `json:"result_amount"`
	PriceImpact  string `json:"price_impact"`
	Available    bool   `json:"available"`

	AmountInUSDC  string `json:"amount_in_usdc"`
	AmountOutUSDC string `json:"amount_out_usdc"`

	TotalFeeAmount     string `json:"total_fee_amount"`
	TotalFeeAmountUSDC string `json:"total_fee_amount_usdc"`

	PercentFee           string `json:"percent_fee"`
	PercentFeeAmount     string `json:"percent_fee_amount"`
	PercentFeeAmountUSDC string `json:"percent_fee_amount_usdc"`

	FixedFee           string `json:"fixed_fee"`
	FixedFeeAmount     string `json:"fixed_fee_amount"`
	FixedFeeAmountUSDC string `json:"fixed_fee_amount_usdc"`
}
