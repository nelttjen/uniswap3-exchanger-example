package money

import (
	"fmt"
	"math/big"
	"testing"

	"github.com/shopspring/decimal"
)

func TestNewFromBigInt(t *testing.T) {
	n1 := decimal.NewFromBigInt(big.NewInt(60000000), -8)
	n2 := decimal.NewFromBigInt(big.NewInt(6), -8)

	fmt.Println(n1.BigInt())
	fmt.Println(n1.String())
	fmt.Println(n2.IntPart())
	fmt.Println(n2.String())
}
