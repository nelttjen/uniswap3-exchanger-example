package exchange

import (
	"errors"
)

var (
	ErrExchangeNotRegistered = errors.New("exchange not registered")
	ErrNetworkNotSupported   = errors.New("network not supported")
	ErrBadAmount             = errors.New("bad amount")
	ErrAmountTooLow          = errors.New("amount too low")
	ErrCannotGetUSDCRate     = errors.New("cannot get USDC rate for token")
)
