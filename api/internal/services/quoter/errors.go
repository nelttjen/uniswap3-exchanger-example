package quoter

import (
	"errors"
)

var (
	ErrInvalidAmount         = errors.New("invalid amount")
	ErrNegativeAmount        = errors.New("negative amount")
	ErrCannotGetExchangeRate = errors.New("cannot get exchange rate")
)
