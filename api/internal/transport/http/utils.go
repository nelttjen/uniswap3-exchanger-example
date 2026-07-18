package http

import (
	"context"
	"slices"

	"api/internal/errs"
	"api/internal/repo/gen/users"
	"api/internal/services/auth"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type ValidationMixin struct {
	V *validator.Validate
}

func (v *ValidationMixin) ValidateRequest(ctx *fiber.Ctx, req interface{}) (error, bool) {
	if err := ctx.BodyParser(req); err != nil {
		return errs.SendErrorFiber(ctx, errs.FiberParseError()), false
	}
	err := v.V.Struct(req)
	if err != nil {
		return errs.SendErrorFiberStruct(ctx, errs.NewValidateError(err)), false
	}
	return nil, true
}

func (v *ValidationMixin) ValidateQuery(ctx *fiber.Ctx, req interface{}) (error, bool) {
	if err := ctx.QueryParser(req); err != nil {
		return errs.SendErrorFiber(ctx, errs.FiberQueryParseError()), false
	}

	err := v.V.Struct(req)
	if err != nil {
		return errs.SendErrorFiberStruct(ctx, errs.NewValidateError(err)), false
	}
	return nil, true
}

type UserCtxMixin struct{}

func (u *UserCtxMixin) GetUserIDFromCtx(ctx *fiber.Ctx) (uuid.UUID, error, bool) {
	userCtx := ctx.UserContext()

	user := userCtx.Value(auth.ContextKeyUser)
	if user == nil {
		return uuid.Nil, errs.SendErrorFiber(ctx, errs.InvalidTokenError()), false
	}

	jwtUser, ok := user.(auth.JWTUser)
	if !ok || jwtUser.ID == uuid.Nil {
		return uuid.Nil, errs.SendErrorFiber(ctx, errs.InvalidTokenError()), false
	}

	return jwtUser.ID, nil, true
}

func (u *UserCtxMixin) GetUserFromCtx(ctx *fiber.Ctx) (auth.JWTUser, error, bool) {
	userCtx := ctx.UserContext()
	user := userCtx.Value(auth.ContextKeyUser)
	if user == nil {
		return auth.JWTUser{}, errs.SendErrorFiber(ctx, errs.InvalidTokenError()), false
	}
	jwtUser, ok := user.(auth.JWTUser)
	if !ok {
		return auth.JWTUser{}, errs.SendErrorFiber(ctx, errs.InvalidTokenError()), false
	}
	return jwtUser, nil, true
}

func (u *UserCtxMixin) SoftGetUserFromCtx(ctx *fiber.Ctx) auth.JWTUser {
	userCtx := ctx.UserContext()
	user := userCtx.Value(auth.ContextKeyUser)
	if user == nil {
		return auth.JWTUser{}
	}
	jwtUser, ok := user.(auth.JWTUser)
	if !ok {
		return auth.JWTUser{}
	}
	return jwtUser
}

func (u *UserCtxMixin) IsAdmin(user auth.JWTUser) bool {
	return user.ID != uuid.Nil && slices.Contains([]users.UserRole{users.UserRoleAdmin}, users.UserRole(user.Role))
}

func (u *UserCtxMixin) CtxWithUser(ctx *fiber.Ctx, user auth.JWTUser) context.Context {
	var reqctx context.Context = ctx.Context()
	reqctx = context.WithValue(reqctx, auth.ContextKeyUser, user)
	return reqctx
}
