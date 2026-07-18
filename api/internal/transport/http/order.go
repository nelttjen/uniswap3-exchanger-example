package http

import (
	"errors"

	"api/internal/dto"
	"api/internal/errs"
	"api/internal/models"
	"api/internal/services/exchange"
	"api/internal/services/order"
	"api/pkg/utils/postgres"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func (r *UniversalRouter) CreateOrder(ctx *fiber.Ctx) error {
	var req dto.MakeOrderRequest
	err, ok := r.ValidateRequest(ctx, &req)
	if err != nil || !ok {
		return err
	}

	userID, err, ok := r.GetUserIDFromCtx(ctx)
	if err != nil || !ok {
		return err
	}

	nw := models.RegisteredNetwork(req.Network)
	if !nw.IsValid() {
		return errs.SendErrorFiber(ctx, errs.NetworkNotRegisteredError())
	}

	orderID, err := r.orderService.MakeOrder(ctx.Context(), order.MakeOrderParams{
		UserID:            userID,
		TokenAddressIn:    req.TokenAddressIn,
		TokenAddressOut:   req.TokenAddressOut,
		Network:           nw,
		AddressFrom:       req.WalletAddress,
		AmountIn:          req.Amount,
		QuotedAmountShown: req.QuotedAmountShown,
		SlippageTolerance: req.SlippageTolerance,
		PaymentWalletType: req.PaymentWalletType,
	})

	if err != nil {
		switch {
		case errors.Is(err, order.ErrWalletBlacklisted):
			return errs.SendErrorFiber(ctx, errs.WalletBlacklistedError())
		case errors.Is(err, order.ErrActiveOrderExists):
			return errs.SendErrorFiber(ctx, errs.ActiveOrderExistsError())
		case errors.Is(err, order.ErrQuoteOutOfRange):
			return errs.SendErrorFiber(ctx, errs.QuoteOutOfRangeError())
		case errors.Is(err, order.ErrBadQuoteParams):
			return errs.SendErrorFiber(ctx, errs.BadQuoteParamsError())
		case errors.Is(err, order.ErrBadWalletType):
			return errs.SendErrorFiber(ctx, errs.BadQuoteParamsError())
		case errors.Is(err, exchange.ErrExchangeNotRegistered):
			return errs.SendErrorFiber(ctx, errs.ExchangeNotRegisteredError())
		case errors.Is(err, exchange.ErrAmountTooLow), errors.Is(err, exchange.ErrBadAmount):
			return errs.SendErrorFiber(ctx, errs.AmountTooLowToQuoteCommissionError())
		}
		return errs.RespondInternal(ctx)
	}

	return ctx.JSON(dto.MakeOrderResponse{OrderID: orderID.String()})
}

func (r *UniversalRouter) GetOrderPayment(ctx *fiber.Ctx) error {
	userID, err, ok := r.GetUserIDFromCtx(ctx)
	if err != nil || !ok {
		return err
	}

	orderID, parseErr := uuid.Parse(ctx.Params("id"))
	if parseErr != nil {
		return errs.SendErrorFiber(ctx, errs.OrderNotFoundError())
	}

	info, err := r.orderService.GetPaymentInfo(ctx.Context(), orderID, userID)
	if err != nil {
		if errors.Is(err, order.ErrOrderNotFound) {
			return errs.SendErrorFiber(ctx, errs.OrderNotFoundError())
		}
		return errs.RespondInternal(ctx)
	}

	return ctx.JSON(dto.OrderPaymentInfoResponse{
		OrderID: info.ID.String(),
		Status:  string(info.Status),
		Network: string(info.Network),

		TokenInAddress:  info.TokenInAddress,
		TokenInSymbol:   info.TokenInSymbol,
		TokenOutAddress: info.TokenOutAddress,
		TokenOutSymbol:  info.TokenOutSymbol,

		AmountIn:      postgres.NumericToString(info.AmountIn),
		AmountOut:     postgres.NumericToString(info.AmountOut),
		AmountInUSDC:  postgres.NumericToString(info.AmountInUsdc),
		AmountOutUSDC: postgres.NumericToString(info.AmountOutUsdc),

		CommissionPercent:       postgres.NumericToString(info.CommissionPercentSnapshot),
		CommissionFixedUSDC:     postgres.NumericToString(info.CommissionFixedUsdcSnapshot),
		CommissionAmountPercent: postgres.NumericToString(info.CommissionAmountPercent),
		CommissionAmountFixed:   postgres.NumericToString(info.CommissionAmountFixed),

		SlippageTolerance:  postgres.NumericToString(info.SlippageTolerance),
		InitialQuoteAmount: postgres.NumericToString(info.InitialQuoteAmount),
		QuoteAmount:        postgres.NumericToString(info.QuoteAmount),

		ClientAddress:  info.ClientAddress,
		PaymentAddress: info.PaymentAddress, // empty until issued -> omitted in JSON

		CreatedAt: info.CreatedAt.Time,
	})
}

func (r *UniversalRouter) ConfirmChangedQuote(ctx *fiber.Ctx) error {
	var req dto.ConfirmChangedQuoteRequest
	err, ok := r.ValidateRequest(ctx, &req)
	if err != nil || !ok {
		return err
	}

	userID, err, ok := r.GetUserIDFromCtx(ctx)
	if err != nil || !ok {
		return err
	}

	orderID, parseErr := uuid.Parse(ctx.Params("id"))
	if parseErr != nil {
		return errs.SendErrorFiber(ctx, errs.OrderNotFoundError())
	}

	if err := r.orderService.ConfirmChangedQuote(ctx.Context(), orderID, userID, req.Quote); err != nil {
		switch {
		case errors.Is(err, order.ErrBadQuoteAmount):
			return errs.SendErrorFiber(ctx, errs.BadQuoteAmountError())
		case errors.Is(err, order.ErrQuoteChangeNotPending):
			return errs.SendErrorFiber(ctx, errs.QuoteChangeNotPendingError())
		}
		return errs.RespondInternal(ctx)
	}

	return ctx.JSON(dto.OrderQuoteActionResponse{OrderID: orderID.String(), Status: "approval_pending"})
}

func (r *UniversalRouter) DeclineChangedQuote(ctx *fiber.Ctx) error {
	userID, err, ok := r.GetUserIDFromCtx(ctx)
	if err != nil || !ok {
		return err
	}

	orderID, parseErr := uuid.Parse(ctx.Params("id"))
	if parseErr != nil {
		return errs.SendErrorFiber(ctx, errs.OrderNotFoundError())
	}

	if err := r.orderService.DeclineChangedQuote(ctx.Context(), orderID, userID); err != nil {
		if errors.Is(err, order.ErrQuoteChangeNotPending) {
			return errs.SendErrorFiber(ctx, errs.QuoteChangeNotPendingError())
		}
		return errs.RespondInternal(ctx)
	}

	return ctx.JSON(dto.OrderQuoteActionResponse{OrderID: orderID.String(), Status: "refunding"})
}
