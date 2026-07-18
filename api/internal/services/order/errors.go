package order

import (
	"errors"
)

var (
	ErrExchangeDirectionNotFound = errors.New("exchange direction not found")
	ErrQuoteOutOfRange           = errors.New("quote changed beyond slippage tolerance")
	ErrWalletBlacklisted         = errors.New("wallet is blacklisted")
	ErrOrderNotFound             = errors.New("order not found")
	ErrActiveOrderExists         = errors.New("wallet already has an active order")
	ErrQuoteChangeNotPending     = errors.New("order is not waiting for quote confirmation")
	ErrBadQuoteAmount            = errors.New("quote amount must be positive")
	ErrBadWalletType             = errors.New("payment wallet type must be eoa or safe")
	ErrBadQuoteParams            = errors.New("invalid quote params")
)
