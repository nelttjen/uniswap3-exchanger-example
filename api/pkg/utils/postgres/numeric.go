package postgres

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

// StringToNumeric parses a human-readable decimal string (like "0.15") into pgtype.Numeric.
func StringToNumeric(s string) (pgtype.Numeric, error) {
	var num pgtype.Numeric
	if err := num.Scan(s); err != nil {
		return pgtype.Numeric{}, fmt.Errorf("parse %q as numeric: %w", s, err)
	}
	return num, nil
}
