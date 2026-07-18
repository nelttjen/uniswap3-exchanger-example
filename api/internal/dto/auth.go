package dto

import (
	authservice "api/internal/services/auth"
	"github.com/google/uuid"
)

type RegisterRequest struct {
	Username string `json:"username" validate:"required,min=4,max=64,username_regex"`
	Email    string `json:"email" validate:"email,excludes=+"`
	Password string `json:"password" validate:"required,min=6,max=128,password_regex"`
}

// password 6~128 symbols, only letters, numbers, and special characters
// email ensure without + (do not allow like artemy96+1@gmail.com, only artemy96@gmail.com)
// username only letters, numbers, and "_-.", 4~64 symbols
type LoginRequest struct {
	Email    string `json:"email" validate:"required"` // accepts both email and username
	Password string `json:"password" validate:"required"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}
type LoginResponse struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	User         JWTUser `json:"user"`
}

func FromAuthServiceTokens(result authservice.TokensResponse) LoginResponse {
	return LoginResponse{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		User: JWTUser{
			ID:       result.User.ID,
			Username: result.User.Username,
			Email:    result.User.Email,
			Role:     result.User.Role,
		},
	}
}

type JWTUser struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
	Role     string    `json:"role"`
}
