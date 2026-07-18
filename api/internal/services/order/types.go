package order

import (
	"api/internal/models"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type MakeOrderParams struct {
	UserID            uuid.UUID
	TokenAddressIn    string // token0
	TokenAddressOut   string // token1
	Network           models.RegisteredNetwork
	AddressFrom       string          // user address
	AmountIn          string          // human-readable (like 0.1 ETH (exchangedir in token))
	QuotedAmountShown string          // quoted amount shown on user creation so we can use it as a starting point
	SlippageTolerance decimal.Decimal // like 5.00%
	PaymentWalletType string          // eoa | safe
}
