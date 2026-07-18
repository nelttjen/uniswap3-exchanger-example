package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

func TestNumericToDecimal(t *testing.T) {
	tests := []struct {
		name     string
		input    pgtype.Numeric
		expected decimal.Decimal
	}{
		{
			name: "valid numeric",
			input: func() pgtype.Numeric {
				var num pgtype.Numeric
				_ = num.Scan("19.99")
				return num
			}(),
			expected: func() decimal.Decimal {
				d, _ := decimal.NewFromString("19.99")
				return d
			}(),
		},
		{
			name:     "invalid numeric",
			input:    pgtype.Numeric{Valid: false},
			expected: decimal.Zero,
		},
		{
			name: "zero numeric",
			input: func() pgtype.Numeric {
				var num pgtype.Numeric
				_ = num.Scan("0")
				return num
			}(),
			expected: decimal.Zero,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NumericToDecimal(tt.input)
			expected, _ := decimal.NewFromString(tt.expected.String())

			if !result.Equal(expected) {
				t.Errorf("NumericToDecimal() = %v, want %v", result, expected)
			}
		})
	}
}

func TestDecimalToNumeric(t *testing.T) {
	dec, _ := decimal.NewFromString("19.99")
	num := DecimalToNumeric(dec)

	if !num.Valid {
		t.Errorf("DecimalToNumeric() returned invalid numeric")
	}

	// Convert back to verify
	result := NumericToDecimal(num)
	if !result.Equal(dec) {
		t.Errorf("Round trip conversion failed: %v != %v", result, dec)
	}
}

func TestNumericToDecimalWithError(t *testing.T) {
	// Test valid case
	var validNum pgtype.Numeric
	_ = validNum.Scan("19.99")

	dec, err := NumericToDecimalWithError(validNum)
	if err != nil {
		t.Errorf("NumericToDecimalWithError() returned unexpected error: %v", err)
	}

	expected, _ := decimal.NewFromString("19.99")
	if !dec.Equal(expected) {
		t.Errorf("NumericToDecimalWithError() = %v, want %v", dec, expected)
	}

	// Test invalid case
	invalidNum := pgtype.Numeric{Valid: false}
	_, err = NumericToDecimalWithError(invalidNum)
	if err == nil {
		t.Errorf("NumericToDecimalWithError() should return error for invalid numeric")
	}
}
