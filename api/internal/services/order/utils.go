package order

import (
	"api/pkg/tokenamount"
	"api/pkg/utils/postgres"
	"github.com/jackc/pgx/v5/pgtype"
)

// for storing first conversion error
type numericConv struct{ err error }

func (c *numericConv) str(s string) pgtype.Numeric {
	n, err := postgres.StringToNumeric(s)
	if err != nil && c.err == nil {
		c.err = err
	}
	return n
}

func (c *numericConv) tokenAmount(t *tokenamount.TokenAmount) pgtype.Numeric {
	n, err := t.ToNumeric()
	if err != nil && c.err == nil {
		c.err = err
	}
	return n
}

func (c *numericConv) tokenAmountOpt(t *tokenamount.TokenAmount) pgtype.Numeric {
	if t == nil {
		return pgtype.Numeric{}
	}
	return c.tokenAmount(t)
}
