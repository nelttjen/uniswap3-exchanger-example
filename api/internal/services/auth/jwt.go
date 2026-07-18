package auth

import (
	"time"

	"api/internal/config"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	ContextKeyUser         = "jwt_user"
	ContextKeyTokenID      = "jwt_token_id"
	ContextKeyTokenType    = "jwt_token_type"
	ContextKeyTokenVersion = "jwt_token_version"
)

type JWTService interface {
	EncodeTokens(user JWTUser) (Tokens, error)
	RefreshToken(refreshToken string) (TokensResponse, error)
	ValidateToken(token string, tokenType TokenType) (TokenClaims, error)
	DebugToken(tokenType TokenType) string
}

type service struct {
	logger          *zap.Logger
	jwtSecret       []byte
	tokenVersion    string
	tokenExpireTime map[TokenType]time.Duration
}

func NewJWTService(c config.Config, logger *zap.Logger) JWTService {
	return &service{
		logger:       logger,
		jwtSecret:    []byte(c.Services.JWT.Secret),
		tokenVersion: c.Services.JWT.Version,
		tokenExpireTime: map[TokenType]time.Duration{
			TokenTypeAuth:    c.Services.JWT.AuthTimeout,
			TokenTypeRefresh: c.Services.JWT.RefreshTimeout,
		},
	}
}

func (s *service) encodeJWTForUser(user JWTUser, tokenType TokenType) (string, error) {
	eatDuration := s.tokenExpireTime[tokenType]
	claims := TokenClaims{
		User:    user,
		Type:    string(tokenType),
		Version: s.tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(eatDuration)),
			ID:        uuid.New().String(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.jwtSecret)
}

// ValidateToken errors:
// ErrTokenInvalid - token is invalid (singing method, parse, bad claims)
// ErrTokenExpired - token is expired
// ErrTokenTypeInvalid - token type is invalid (required auth but received refresh token)
func (s *service) ValidateToken(tokenString string, tokenType TokenType) (TokenClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &TokenClaims{},
		func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, ErrTokenInvalid
			}
			return s.jwtSecret, nil
		},
	)
	if err != nil {
		s.logger.Debug("Failed to parse jwt token", zap.Error(err), zap.String("token", tokenString))
		return TokenClaims{}, ErrTokenInvalid
	}

	if !token.Valid {
		return TokenClaims{}, ErrTokenExpired
	}

	claims, ok := token.Claims.(*TokenClaims)
	if !ok {
		s.logger.Warn("Invalid jwt token claims", zap.String("token", tokenString), zap.Any("claims", token.Claims))
		return TokenClaims{}, ErrTokenInvalid
	}

	if claims.Type != string(tokenType) {
		return TokenClaims{}, ErrTokenTypeInvalid
	}

	return *claims, nil
}

// RefreshToken errors:
// ErrTokenInvalid - token is invalid (singing method, parse, bad claims)
// ErrTokenExpired - token is expired
// ErrTokenTypeInvalid - token type is invalid (required auth but received refresh token)
// ErrTokenEncodeInternal - failed to encode JWT token
func (s *service) RefreshToken(tokenString string) (TokensResponse, error) {
	claims, err := s.ValidateToken(tokenString, TokenTypeRefresh)
	if err != nil {
		return TokensResponse{}, err
	}
	tokens, err := s.EncodeTokens(claims.User)
	if err != nil {
		return TokensResponse{}, ErrTokenEncodeInternal
	}
	return TokensResponse{
		Tokens: tokens,
		User:   claims.User,
	}, nil
}

// EncodeTokens errors:
// ErrTokenEncodeInternal - failed to encode JWT token
func (s *service) EncodeTokens(user JWTUser) (Tokens, error) {
	access, err := s.encodeJWTForUser(user, TokenTypeAuth)
	if err != nil {
		return Tokens{}, ErrTokenEncodeInternal
	}
	refresh, err := s.encodeJWTForUser(user, TokenTypeRefresh)
	if err != nil {
		return Tokens{}, ErrTokenEncodeInternal
	}
	return Tokens{
		AccessToken:  access,
		RefreshToken: refresh,
	}, nil
}

var debugUser = JWTUser{
	ID:       uuid.Nil,
	Username: "none",
	Email:    "none@example.com",
}

func (s *service) DebugToken(tokenType TokenType) string {
	debugToken, _ := s.encodeJWTForUser(debugUser, tokenType)
	return debugToken
}
