package auth

import (
	"api/internal/services/auth"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

type Middleware interface {
	RequireAuth(authScheme ...string) fiber.Handler
	OptionalAuth(authScheme ...string) fiber.Handler
}

type middleware struct {
	logger  *zap.Logger
	Service auth.Service
}

func NewMiddleware(s auth.Service, logger *zap.Logger) Middleware {
	return &middleware{
		logger:  logger,
		Service: s,
	}
}
