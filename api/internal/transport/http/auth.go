package http

import (
	"errors"
	"fmt"

	"api/internal/dto"
	"api/internal/errs"
	authservice "api/internal/services/auth"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

// Login
// @Summary Login user
// @Description Login user by email and password (username is to do)
// @Tags auth
// @ID login
// @Accept json
// @Produce json
// @Param request body dto.LoginRequest true "Email and Password"
// @Success 200 {object} dto.LoginResponse "OK"
// @Failure 400 {object} pkgerrs.HttpError "invalid request / invalid username/password pair"
// @Failure 500 {object} pkgerrs.HttpError "server error"
// @Router /auth/login [post]
func (r *UniversalRouter) Login(ctx *fiber.Ctx) error {
	var req dto.LoginRequest
	if err, ok := r.ValidateRequest(ctx, &req); !ok {
		return err
	}

	result, err := r.authService.Login(ctx.Context(), authservice.LoginParams{
		Identifier: req.Email,
		Password:   req.Password,
	})
	if err != nil {
		switch {
		case errors.Is(err, authservice.ErrUserInvalidCredentials):
			return errs.SendErrorFiber(ctx, errs.InvalidEmailOrPasswordError())
		case errors.Is(err, authservice.ErrTokenEncodeInternal):
			return errs.SendErrorFiber(ctx, errs.TokenCreationError())
		default:
			r.logger.Warn("unhandled err type received while logging", zap.Error(err), zap.String("type", fmt.Sprintf("%t", err)))
			return errs.RespondInternal(ctx)
		}
	}

	return ctx.JSON(dto.FromAuthServiceTokens(result))
}

// Register
// @Summary Register user
// @Description Non-otp simple registration
// @Tags auth
// @ID register
// @Accept json
// @Produce json
// @Param request body dto.RegisterRequest true "Email and Password"
// @Success 200 {object} dto.LoginResponse "OK"
// @Failure 400 {object} pkgerrs.HttpError "invalid request"
// @Failure 409 {object} pkgerrs.HttpError "email/username taken"
// @Failure 410 {object} pkgerrs.HttpError "endpoint deprecated"
// @Failure 500 {object} pkgerrs.HttpError "server error"
// @Deprecated
// @Router /auth/register [post]
func (r *UniversalRouter) Register(ctx *fiber.Ctx) error {
	var req dto.RegisterRequest
	if err, ok := r.ValidateRequest(ctx, &req); !ok {
		return err
	}

	result, err := r.authService.Register(ctx.Context(), authservice.RegisterParams{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		switch {
		case errors.Is(err, authservice.ErrEmailAlreadyTaken):
			return errs.SendErrorFiber(ctx, errs.EmailTakenError())
		case errors.Is(err, authservice.ErrUsernameAlreadyTaken):
			return errs.SendErrorFiber(ctx, errs.UsernameTakenError())
		case errors.Is(err, authservice.ErrTokenEncodeInternal):
			return errs.SendErrorFiber(ctx, errs.TokenCreationError())
		default:
			r.logger.Warn("unhandled err type received while registering", zap.Error(err), zap.String("type", fmt.Sprintf("%t", err)))
			return errs.RespondInternal(ctx)
		}
	}

	return ctx.JSON(dto.FromAuthServiceTokens(result))
}

// Validate
// @Summary Validate auth
// @Description Validates that provided bearer token is ok
// @Tags auth
// @ID validate
// @Security JWT
// @Produce json
// @Success 204 "OK"
// @Failure 400 {object} pkgerrs.HttpError "invalid request"
// @Failure 401 {object} pkgerrs.HttpError "invalid token"
// @Failure 500 {object} pkgerrs.HttpError "server error"
// @Router /auth/validate [get]
func (r *UniversalRouter) Validate(ctx *fiber.Ctx) error {
	return ctx.SendStatus(fiber.StatusNoContent)
}

// Refresh
// @Summary Refresh token
// @Description Refresh token
// @Tags auth
// @ID refresh
// @Accept json
// @Produce json
// @Param request body dto.RefreshRequest true "Refresh token"
// @Success 200 {object} dto.LoginResponse "OK"
// @Failure 400 {object} pkgerrs.HttpError "invalid request"
// @Failure 401 {object} pkgerrs.HttpError "invalid token"
// @Failure 409 {object} pkgerrs.HttpError "email/username taken"
// @Failure 500 {object} pkgerrs.HttpError "server error"
// @Router /auth/refresh [post]
func (r *UniversalRouter) Refresh(ctx *fiber.Ctx) error {
	var req dto.RefreshRequest
	if err, ok := r.ValidateRequest(ctx, &req); !ok {
		return err
	}

	result, err := r.authService.Refresh(ctx.Context(), req.RefreshToken)
	if err != nil {
		switch {
		case errors.Is(err, authservice.ErrTokenInvalid):
			return errs.SendErrorFiber(ctx, errs.InvalidTokenError())
		case errors.Is(err, authservice.ErrTokenExpired):
			return errs.SendErrorFiber(ctx, errs.TokenExpiredError())
		case errors.Is(err, authservice.ErrTokenVersionTooLow):
			return errs.SendErrorFiber(ctx, errs.TokenVersionTooLowError())
		case errors.Is(err, authservice.ErrTokenEncodeInternal):
			return errs.SendErrorFiber(ctx, errs.TokenCreationError())
		case errors.Is(err, authservice.ErrTokenTypeInvalid):
			return errs.SendErrorFiber(ctx, errs.InvalidTokenError().SetStatusCode("invalid_token_type"))
		default:
			r.logger.Warn("unhandled err type received while validating token", zap.Error(err), zap.String("type", fmt.Sprintf("%t", err)))
			return errs.RespondInternal(ctx)
		}
	}
	return ctx.JSON(dto.FromAuthServiceTokens(result))
}
