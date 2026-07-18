package http

import (
	"errors"
	"log"

	"api/internal/dto"
	"api/internal/errs"
	"api/internal/models"
	"api/internal/services/exchange"
	"api/pkg/tokenamount"
	"api/pkg/utils/ptr"
	"github.com/gofiber/fiber/v2"
)

func (r *UniversalRouter) ListAvailableTokens(ctx *fiber.Ctx) error {
	var regNetwork *models.RegisteredNetwork

	network := ctx.Query("network")

	if network != "" {
		if !models.RegisteredNetwork(network).IsValid() {
			return errs.SendErrorFiber(ctx, errs.NetworkNotRegisteredError())
		}
		regNetwork = ptr.PointerOf(models.RegisteredNetwork(network))
	}

	tokens, err := r.excService.ListAvailableTokens(ctx.Context(), regNetwork)
	if err != nil {
		return errs.RespondInternal(ctx)
	}

	return ctx.JSON(dto.AvailableTokenList(tokens))
}

func (r *UniversalRouter) ListAvailableExchanges(ctx *fiber.Ctx) error {
	network := models.RegisteredNetwork(ctx.Query("network"))

	if !network.IsValid() {
		return errs.SendErrorFiber(ctx, errs.NetworkNotRegisteredError())
	}

	address := ctx.Params("address0")

	exchanges, err := r.excService.ListAvailableExchanges(ctx.Context(), address, network)
	if err != nil {
		return errs.RespondInternal(ctx)
	}

	return ctx.JSON(dto.AvailableExchangeList(exchanges, string(network)))
}

func (r *UniversalRouter) GetQuote(ctx *fiber.Ctx) error {
	network := models.RegisteredNetwork(ctx.Query("network"))

	if !network.IsValid() {
		return errs.SendErrorFiber(ctx, errs.NetworkNotRegisteredError())
	}

	address0 := ctx.Params("address0")
	address1 := ctx.Params("address1")
	amount := ctx.Query("amount")

	quote, err := r.excService.GetQuote(ctx.Context(), address0, address1, amount, network)
	if err != nil {
		if errors.Is(err, exchange.ErrAmountTooLow) || errors.Is(err, exchange.ErrBadAmount) {
			return errs.SendErrorFiber(ctx, errs.AmountTooLowToQuoteCommissionError())
		}
		log.Print("ale", err)
		return errs.RespondInternal(ctx)
	}

	return ctx.JSON(dto.QuoteResponse{
		ResultAmount:         quote.ResultAmount.String(),
		PriceImpact:          quote.PriceImpact,
		Available:            quote.Available,
		AmountInUSDC:         amountString(quote.AmountInUSDC),
		AmountOutUSDC:        amountString(quote.AmountOutUSDC),
		TotalFeeAmount:       quote.TotalFeeAmount.String(),
		TotalFeeAmountUSDC:   amountString(quote.TotalFeeAmountUSDC),
		PercentFee:           quote.PercentFee,
		PercentFeeAmount:     quote.PercentFeeAmount.String(),
		PercentFeeAmountUSDC: amountString(quote.PercentFeeAmountUSDC),
		FixedFee:             quote.FixedFee,
		FixedFeeAmount:       amountString(quote.FixedFeeAmount),
		FixedFeeAmountUSDC:   amountString(quote.FixedFeeUSDCAmount),
	})
}

func amountString(t *tokenamount.TokenAmount) string {
	if t == nil {
		return ""
	}
	return t.String()
}
