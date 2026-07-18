package postgres

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

// StringToNumeric parses a human-readable decimal string (like "0.15") into pgtype.Numeric.
func StringToNumeric(s string) (pgtype.Numeric, error) {
	var num pgtype.Numeric
	if err := num.Scan(s); err != nil {
		return pgtype.Numeric{}, fmt.Errorf("parse %q as numeric: %w", s, err)
	}
	return num, nil
}

// NumericToString renders pgtype.Numeric exactly (via big.Int, no float64 round-trip);
// empty string for NULL values
func NumericToString(num pgtype.Numeric) string {
	if !num.Valid || num.Int == nil {
		return ""
	}
	return decimal.NewFromBigInt(num.Int, num.Exp).String()
}
