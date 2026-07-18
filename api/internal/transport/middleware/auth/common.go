package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"api/internal/errs"
	"api/internal/services/auth"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

const DefaultAuthScheme = "bearer"
const HeaderKey = "Authorization"

func extractToken(authHeader string, expectedScheme string) (string, bool) {
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != strings.ToLower(expectedScheme) {
		return "", false
	}
	return parts[1], true
}

func (mw *middleware) RequireAuth(authScheme ...string) fiber.Handler {
	var scheme string
	if len(authScheme) > 0 {
		scheme = strings.ToLower(authScheme[0])
	} else {
		scheme = DefaultAuthScheme
	}
	handler := func(c *fiber.Ctx) error {
		token, ok := extractToken(c.Get(HeaderKey), scheme)
		if !ok {
			// Fallback to cookie
			token = c.Cookies("access_token")
			if token == "" {
				return errs.SendErrorFiber(c, errs.AuthHeaderMissingError(HeaderKey, scheme))
			}
		}

		claims, err := mw.Service.Validate(c.Context(), token)
		if err != nil {
			switch {
			case errors.Is(err, auth.ErrTokenExpired):
				return errs.SendErrorFiber(c, errs.TokenExpiredError())
			case errors.Is(err, auth.ErrTokenInvalid):
				return errs.SendErrorFiber(c, errs.InvalidTokenError())
			case errors.Is(err, auth.ErrTokenTypeInvalid):
				return errs.SendErrorFiber(c, errs.InvalidTokenError().SetStatusCode("invalid_token_type"))
			case errors.Is(err, auth.ErrTokenVersionTooLow):
				return errs.SendErrorFiber(c, errs.TokenVersionTooLowError())
			default:
				mw.logger.Warn("unhandled err type received while validating token",
					zap.Error(err), zap.String("type", fmt.Sprintf("%t", err)),
				)
				return errs.SendErrorFiber(c, errs.InvalidTokenError())
			}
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
