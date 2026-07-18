package money

import (
	"strings"

	"api/pkg/utils/types"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

var decimal10 = decimal.NewFromInt(10)
var Zero = Money{
	Amount: decimal.Zero,
}

type Money struct {
	Amount       decimal.Decimal
	decimalPlace int
}

func NewFromString(amount string, decimalPlace int) (Money, error) {
	if amount == "" {
		return Zero, nil
	}

	cnt := CountDigitsAfterDot(amount)
	if cnt != 0 && cnt < decimalPlace {
		amount = amount + strings.Repeat("0", decimalPlace-cnt)
	}

	d, err := decimal.NewFromString(amount)
	if err != nil {
		return Money{}, err
	}

	return Money{
		Amount:       d,
		decimalPlace: decimalPlace,
	}, nil
}

func NewFromDecimal(amount decimal.Decimal, decimalPlace int) Money {
	return Money{
		Amount:       amount,
		decimalPlace: decimalPlace,
	}
}

func NewFromNumeric[t types.Numeric](num t, decimalPlace int) Money {
	return Money{
		Amount:       decimal.NewFromFloat(float64(num)),
		decimalPlace: decimalPlace,
	}
}

func NewFromPGNumeric(numeric pgtype.Numeric, decimalPlace int) Money {
	d := decimal.NewFromBigInt(numeric.Int, int32(decimalPlace)*-1)

	if numeric.Exp > 0 {
		d = d.Mul(decimal10.Pow(decimal.NewFromInt(int64(numeric.Exp))))
	}

	return Money{
		decimalPlace: decimalPlace,
		Amount:       d,
	}
}

func (m Money) PGNumeric() (pgtype.Numeric, error) {
	newAmount := m.Amount.Mul(decimal10.Pow(decimal.NewFromInt(int64(m.decimalPlace))))

	pgIn := pgtype.Numeric{
		Int:   newAmount.BigInt(),
		Exp:   0,
		Valid: true,
	}

	return pgIn, nil
}

func (m Money) String() string {
	return m.Amount.String()
}

func (m Money) StringWithDecimalPlace() string {
	if m.decimalPlace == 0 {
		return m.String()
	}
	return m.Amount.Mul(decimal10.Pow(decimal.NewFromInt(int64(m.decimalPlace)))).String()
}

func (m Money) IntWithDecimalPlace() int64 {
	return m.Amount.Mul(decimal10.Pow(decimal.NewFromInt(int64(m.decimalPlace)))).IntPart()
}

func (m Money) IntFromDecimalPlace() int64 {
	return m.Amount.Div(decimal10.Pow(decimal.NewFromInt(int64(m.decimalPlace)))).IntPart()
}

func (m Money) DecimalFromDecimalPlace() decimal.Decimal {
	return m.Amount.Div(decimal10.Pow(decimal.NewFromInt(int64(m.decimalPlace))))
}

func CountDigitsAfterDot(str string) int {
	dotIndex := strings.Index(str, ".")
	if dotIndex == -1 {
		return 0
	}

	count := len(str) - dotIndex - 1
	return count
}
