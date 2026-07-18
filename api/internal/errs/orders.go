package errs

import (
	pkgerrs "api/pkg/errors"
)

func WalletBlacklistedError() pkgerrs.SingleErrorExtended {
	return pkgerrs.ForbiddenError().
		SetMsgMessage("Wallet is not allowed").
		SetDevMessage("Wallet address is blacklisted").
		SetStatusCode("wallet_blacklisted")
}

func ActiveOrderExistsError() pkgerrs.SingleErrorExtended {
	return pkgerrs.ConflictError().
		SetMsgMessage("This wallet already has an active order").
		SetDevMessage("Wallet has an order in a non-final status, finish or wait for it first").
		SetStatusCode("active_order_exists")
}

func QuoteOutOfRangeError() pkgerrs.SingleErrorExtended {
	return pkgerrs.ConflictError().
		SetMsgMessage("Quote has changed beyond your slippage tolerance, request a fresh quote").
		SetDevMessage("Fresh quote is below shown_quote * (1 - tolerance), order was not created").
		SetStatusCode("quote_out_of_range")
}

func BadQuoteParamsError() pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetMsgMessage("Invalid quote parameters").
		SetDevMessage("quoted_amount_shown is not a valid amount or slippage_tolerance is out of [0, 100]").
		SetStatusCode("bad_quote_params")
}

func QuoteChangeNotPendingError() pkgerrs.SingleErrorExtended {
	return pkgerrs.ConflictError().
		SetMsgMessage("Order is not waiting for quote confirmation").
		SetDevMessage("Order not found, belongs to another user or is not in quote_changed status").
		SetStatusCode("quote_change_not_pending")
}

func BadQuoteAmountError() pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetMsgMessage("Quote amount must be positive").
		SetDevMessage("Quote amount must be a positive decimal").
		SetStatusCode("bad_quote_amount")
}

func OrderNotFoundError() pkgerrs.SingleErrorExtended {
	return pkgerrs.NotFoundError().
		SetMsgMessage("Order not found").
		SetDevMessage("Order not found or belongs to another user").
		SetStatusCode("order_not_found")
}
