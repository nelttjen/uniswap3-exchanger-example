package order

import (
	"errors"
	"testing"

	"api/pkg/tokenamount"

	"github.com/shopspring/decimal"
)

func amount(t *testing.T, s string) *tokenamount.TokenAmount {
	t.Helper()
	a, err := tokenamount.NewTokenAmountFromString(s, 18)
	if err != nil {
		t.Fatalf("parse amount %q: %v", s, err)
	}
	return a
}

func TestCheckQuoteInRangeAcceptsUnchangedQuote(t *testing.T) {
	shown, err := checkQuoteInRange("19.5", decimal.NewFromFloat(0.5), amount(t, "19.5"))
	if err != nil {
		t.Fatalf("expected acceptance, got %v", err)
	}
	if shown.String() != "19.5" {
		t.Fatalf("expected shown 19.5, got %s", shown.String())
	}
}

func TestCheckQuoteInRangeAcceptsDropWithinTolerance(t *testing.T) {
	_, err := checkQuoteInRange("100", decimal.NewFromFloat(5), amount(t, "96"))
	if err != nil {
		t.Fatalf("expected acceptance within tolerance, got %v", err)
	}
}

func TestCheckQuoteInRangeRejectsDropBeyondTolerance(t *testing.T) {
	_, err := checkQuoteInRange("100", decimal.NewFromFloat(5), amount(t, "90"))
	if !errors.Is(err, ErrQuoteOutOfRange) {
		t.Fatalf("expected ErrQuoteOutOfRange, got %v", err)
	}
}

func TestCheckQuoteInRangeAcceptsPositiveMove(t *testing.T) {
	shown, err := checkQuoteInRange("100", decimal.NewFromFloat(0.5), amount(t, "120"))
	if err != nil {
		t.Fatalf("expected acceptance on positive move, got %v", err)
	}
	if shown.String() != "100" {
		t.Fatalf("expected shown 100 for capping, got %s", shown.String())
	}
}

func TestCheckQuoteInRangeRejectsInvalidTolerance(t *testing.T) {
	_, err := checkQuoteInRange("100", decimal.NewFromInt(150), amount(t, "100"))
	if !errors.Is(err, ErrBadQuoteParams) {
		t.Fatalf("expected ErrBadQuoteParams, got %v", err)
	}
}
