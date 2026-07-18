package postgres

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

func NumericToDecimal(num pgtype.Numeric) decimal.Decimal {
	if !num.Valid {
		return decimal.Zero
	}

	float64Val, err := num.Float64Value()
	if err != nil {
		return decimal.Zero
	}

	return decimal.NewFromFloat(float64Val.Float64)
}

func NumericToDecimalWithError(num pgtype.Numeric) (decimal.Decimal, error) {
	if !num.Valid {
		return decimal.Zero, fmt.Errorf("pgtype.Numeric is not valid")
	}

	float64Val, err := num.Float64Value()
	if err != nil {
		return decimal.Zero, fmt.Errorf("failed to convert pgtype.Numeric to float64: %w", err)
	}

	return decimal.NewFromFloat(float64Val.Float64), nil
}

// NumericToString renders pgtype.Numeric exactly (via big.Int, no float64 round-trip);
// empty string for NULL values
func NumericToString(num pgtype.Numeric) string {
	if !num.Valid || num.Int == nil {
		return ""
	}
	return decimal.NewFromBigInt(num.Int, num.Exp).String()
}

func DecimalToNumeric(dec decimal.Decimal) pgtype.Numeric {
	var num pgtype.Numeric
	err := num.Scan(dec.String())
	if err != nil {
		// Return invalid numeric if scan fails
		return pgtype.Numeric{Valid: false}
	}
	return num
}

func NumericPointerToDecimal(num *pgtype.Numeric) *decimal.Decimal {
	if num == nil || !num.Valid {
		return nil
	}

	dec := NumericToDecimal(*num)
	return &dec
}

func DecimalPointerToNumeric(dec *decimal.Decimal) pgtype.Numeric {
	if dec == nil {
		return pgtype.Numeric{Valid: false}
	}
	return DecimalToNumeric(*dec)
}
