package auth

import (
	"errors"
)

// tokens
var (
	ErrTokenExpired        = errors.New("JWT token is expired")
	ErrTokenInvalid        = errors.New("invalid JWT token")
	ErrTokenTypeInvalid    = errors.New("invalid JWT token type")
	ErrTokenVersionTooLow  = errors.New("invalid JWT token version")
	ErrTokenEncodeInternal = errors.New("failed to encode JWT token")
)

var (
	ErrUserInvalidCredentials = errors.New("invalid identifier or password")
	ErrUserNotFound           = errors.New("user not found")
	ErrEmailAlreadyTaken      = errors.New("email already taken")
	ErrEmailNotRegistered     = errors.New("email not registered")
	ErrUsernameAlreadyTaken   = errors.New("username already taken")
)
