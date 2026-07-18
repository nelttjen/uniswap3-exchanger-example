package dto

import (
	"time"

	"github.com/shopspring/decimal"
)

type MakeOrderRequest struct {
	TokenAddressIn    string          `json:"token_address_in"`
	TokenAddressOut   string          `json:"token_address_out"`
	Network           string          `json:"network"`
	WalletAddress     string          `json:"wallet_address"`
	Amount            string          `json:"amount"`
	QuotedAmountShown string          `json:"quoted_amount_shown"`
	SlippageTolerance decimal.Decimal `json:"slippage_tolerance"`
	PaymentWalletType string          `json:"payment_wallet_type"` // for education project to showcase execution by different types of wallets
}

type MakeOrderResponse struct {
	OrderID string `json:"order_id"`
}

type ConfirmChangedQuoteRequest struct {
	Quote decimal.Decimal `json:"quote"` // human-readable
}

type OrderQuoteActionResponse struct {
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
}

type OrderPaymentInfoResponse struct {
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
	Network string `json:"network"`

	TokenInAddress  string `json:"token_in_address"`
	TokenInSymbol   string `json:"token_in_symbol"`
	TokenOutAddress string `json:"token_out_address"`
	TokenOutSymbol  string `json:"token_out_symbol"`

	AmountIn      string `json:"amount_in"`
	AmountOut     string `json:"amount_out"`
	AmountInUSDC  string `json:"amount_in_usdc,omitempty"`
	AmountOutUSDC string `json:"amount_out_usdc,omitempty"`

	CommissionPercent       string `json:"commission_percent"`
	CommissionFixedUSDC     string `json:"commission_fixed_usdc"`
	CommissionAmountPercent string `json:"commission_amount_percent"`
	CommissionAmountFixed   string `json:"commission_amount_fixed"`

	SlippageTolerance  string `json:"slippage_tolerance"`
	InitialQuoteAmount string `json:"initial_quote_amount"`
	QuoteAmount        string `json:"quote_amount"`

	ClientAddress  string `json:"client_address"`
	PaymentAddress string `json:"payment_address,omitempty"` // empty for order created status

	CreatedAt time.Time `json:"created_at"`
}
