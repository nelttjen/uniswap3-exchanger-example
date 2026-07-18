package auth

import (
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type PasswordService interface {
	HashPassword(password string) (string, error)
	ComparePassword(password, hash string) error
}

type passwordService struct {
	logger *zap.Logger
}

func NewPasswordService(logger *zap.Logger) PasswordService {
	return &passwordService{
		logger: logger,
	}
}

func (s *passwordService) HashPassword(password string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashedPassword), nil
}

func (s *passwordService) ComparePassword(password, hash string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}
