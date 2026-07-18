package tokenamount

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

type TokenAmount struct {
	address  string
	name     string
	decimals int
	raw      *big.Int
}

func NewTokenAmount(decimals int) *TokenAmount {
	return &TokenAmount{
		decimals: decimals,
		raw:      new(big.Int),
	}
}

// NewTokenAmountFromString
// for human-readable string representation of the amount, like 0.1 ETH would be converted to units (big.Int raw)
func NewTokenAmountFromString(amount string, decimals int) (*TokenAmount, error) {
	t := NewTokenAmount(decimals)
	parsed, err := parse(amount, decimals)
	if err != nil {
		return nil, err
	}
	t.raw = parsed
	return t, nil
}

// NewTokenAmountFromStringUnits creates a new TokenAmount from a string representation of the amount in units.
// for example: for 1 USDC use this as 1000000 and decimals 6 (like it is 1.000000 usdc)
func NewTokenAmountFromStringUnits(amount string, decimals int) (*TokenAmount, error) {
	t := NewTokenAmount(decimals)
	raw, ok := new(big.Int).SetString(amount, 10)
	if !ok {
		return nil, fmt.Errorf("failed to parse amount")
	}
	t.raw = raw
	return t, nil
}

func NewTokenAmountFromRaw(raw *big.Int, decimals int) *TokenAmount {
	t := NewTokenAmount(decimals)
	if raw != nil {
		t.raw = new(big.Int).Set(raw)
	}
	return t
}

func (t *TokenAmount) SetName(name string) *TokenAmount {
	t.name = name
	return t
}

func (t *TokenAmount) SetAddress(address string) *TokenAmount {
	t.address = address
	return t
}

func (t *TokenAmount) Address() string {
	return t.address
}

func (t *TokenAmount) Name() string {
	return t.name
}

func (t *TokenAmount) Decimals() int {
	return t.decimals
}

func (t *TokenAmount) Raw() *big.Int {
	return new(big.Int).Set(t.raw)
}

func (t *TokenAmount) AddRaw(amount string) error {
	parsed, err := parse(amount, t.decimals)
	if err != nil {
		return err
	}
	t.raw.Add(t.raw, parsed)
	return nil
}

func (t *TokenAmount) SubRaw(amount string) error {
	parsed, err := parse(amount, t.decimals)
	if err != nil {
		return err
	}
	t.raw.Sub(t.raw, parsed)
	return nil
}

func (t *TokenAmount) Add(raw *big.Int) {
	t.raw.Add(t.raw, raw)
}

func (t *TokenAmount) Sub(raw *big.Int) {
	t.raw.Sub(t.raw, raw)
}

func (t *TokenAmount) IsZero() bool {
	return t.raw.Sign() == 0
}

func (t *TokenAmount) String() string {
	return format(t.raw, t.decimals)
}

// ToNumeric converts the amount to pgtype.Numeric via its human-readable
// representation (so DB stores 0.1, not raw units).
func (t *TokenAmount) ToNumeric() (pgtype.Numeric, error) {
	if t == nil {
		return pgtype.Numeric{}, fmt.Errorf("tokenamount: nil amount")
	}

	var num pgtype.Numeric
	if err := num.Scan(format(t.raw, t.decimals)); err != nil {
		return pgtype.Numeric{}, fmt.Errorf("tokenamount: convert to numeric: %w", err)
	}
	return num, nil
}

func (t *TokenAmount) DeepCopy() *TokenAmount {
	return &TokenAmount{
		address:  t.address,
		name:     t.name,
		decimals: t.decimals,
		raw:      new(big.Int).Set(t.raw),
	}
}

func parse(amount string, decimals int) (*big.Int, error) {
	amount = strings.TrimSpace(amount)
	if amount == "" {
		return nil, fmt.Errorf("tokenamount: empty amount")
	}

	neg := false
	if strings.HasPrefix(amount, "-") {
		neg = true
		amount = amount[1:]
	} else if strings.HasPrefix(amount, "+") {
		amount = amount[1:]
	}

	intPart, fracPart, _ := strings.Cut(amount, ".")
	if len(fracPart) > decimals {
		return nil, fmt.Errorf("tokenamount: amount %q has more than %d decimals", amount, decimals)
	}
	fracPart += strings.Repeat("0", decimals-len(fracPart))

	combined := intPart + fracPart
	if combined == "" {
		return nil, fmt.Errorf("tokenamount: invalid amount %q", amount)
	}

	result, ok := new(big.Int).SetString(combined, 10)
	if !ok {
		return nil, fmt.Errorf("tokenamount: invalid amount %q", amount)
	}
	if neg {
		result.Neg(result)
	}
	return result, nil
}

func format(raw *big.Int, decimals int) string {
	if decimals == 0 {
		return raw.String()
	}

	neg := raw.Sign() < 0
	digits := new(big.Int).Abs(raw).String()
	if len(digits) <= decimals {
		digits = strings.Repeat("0", decimals-len(digits)+1) + digits
	}

	point := len(digits) - decimals
	intPart := digits[:point]
	fracPart := strings.TrimRight(digits[point:], "0")

	out := intPart
	if fracPart != "" {
		out += "." + fracPart
	}
	if neg {
		out = "-" + out
	}
	return out
}
