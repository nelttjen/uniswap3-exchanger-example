package auth

import (
	"context"
	"strings"

	"api/internal/services/auth"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

func (mw *middleware) OptionalAuth(authScheme ...string) fiber.Handler {
	var scheme string
	if len(authScheme) > 0 {
		scheme = strings.ToLower(authScheme[0])
	} else {
		scheme = DefaultAuthScheme
	}
	handler := func(c *fiber.Ctx) error {
		token, ok := extractToken(c.Get(HeaderKey), scheme)
		if !ok {
			// Fallback to cookie for view routes
			token = c.Cookies("access_token")
			if token == "" {
				return c.Next()
			}
		}

		claims, err := mw.Service.Validate(c.Context(), token)
		if err != nil {
			mw.logger.Debug("skipped auth validation", zap.Error(err))
			return c.Next()
		}
		userCtx := c.UserContext()
		userCtx = context.WithValue(userCtx, auth.ContextKeyUser, claims.User)
		userCtx = context.WithValue(userCtx, auth.ContextKeyTokenType, auth.TokenTypeAuth)
		userCtx = context.WithValue(userCtx, auth.ContextKeyTokenVersion, claims.Version)
		userCtx = context.WithValue(userCtx, auth.ContextKeyTokenID, claims.ID)

		c.SetUserContext(userCtx)

		return c.Next()
	}

	return handler
}
