package http

import (
	authservice "api/internal/services/auth"
	"api/internal/services/exchange"
	"api/internal/services/order"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	authmw "api/internal/transport/middleware/auth"
)

type UniversalRouter struct {
	ValidationMixin
	UserCtxMixin
	app    *fiber.App
	logger *zap.Logger

	authmw authmw.Middleware

	excService   exchange.Service
	orderService order.Service
	authService  authservice.Service
}

type UniversalRouterParams struct {
	App          *fiber.App
	Logger       *zap.Logger
	Validator    *validator.Validate
	AuthMW       authmw.Middleware
	ExcService   exchange.Service
	OrderService order.Service
	AuthService  authservice.Service
}

func NewUniversalRouter(
	params UniversalRouterParams,
) *UniversalRouter {
	return &UniversalRouter{
		ValidationMixin: ValidationMixin{V: params.Validator},
		app:             params.App,
		logger:          params.Logger,
		excService:      params.ExcService,
		orderService:    params.OrderService,
		authService:     params.AuthService,
		authmw:          params.AuthMW,
	}
}

func (r *UniversalRouter) RegisterRoutes() {
	{
		tokens := r.app.Group("/tokens")
		tokens.Get("", r.ListAvailableTokens)
		tokens.Get("/:address0/exchanges", r.ListAvailableExchanges)
		tokens.Get("/:address0/exchanges/:address1/quote", r.GetQuote)
		tokens.Post("/:address0/exchanges/:address1", r.CreateOrder)
	}
	{
		auth := r.app.Group("/auth")
		auth.Post("/login", r.Login)
		auth.Post("/register", r.Register)
		auth.Get("/validate", r.Validate, r.authmw.RequireAuth())
		auth.Post("/refresh", r.Refresh)
	}
	{
		orders := r.app.Group("/orders", r.authmw.RequireAuth())
		orders.Post("", r.CreateOrder)
		orders.Get("/:id/payment", r.GetOrderPayment)
		orders.Post("/:id/quote/confirm", r.ConfirmChangedQuote)
		orders.Post("/:id/quote/decline", r.DeclineChangedQuote)
	}
}
