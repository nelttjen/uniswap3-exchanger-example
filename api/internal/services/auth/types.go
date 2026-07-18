package auth

import (
	"github.com/google/uuid"

	"github.com/golang-jwt/jwt/v5"
)

type TokenType string

const (
	TokenTypeAuth    TokenType = "auth"
	TokenTypeRefresh TokenType = "refresh"
)

type Tokens struct {
	AccessToken  string
	RefreshToken string
}

type TokensResponse struct {
	Tokens
	User JWTUser
}

type TokenClaims struct {
	User    JWTUser `json:"user"`
	Type    string  `json:"type"`
	Version string  `json:"version"`
	jwt.RegisteredClaims
}

type JWTUser struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
	Role     string    `json:"role"`
}

type LoginParams struct {
	Identifier string
	Password   string
}

type RegisterParams struct {
	Username string
	Email    string
	Password string
}
