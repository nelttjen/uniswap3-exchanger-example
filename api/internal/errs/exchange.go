package errs

import (
	pkgerrs "api/pkg/errors"
)

func AmountTooLowToQuoteCommissionError() pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetMsgMessage("Amount too low to quote with commission").
		SetDevMessage("Amount too low to quote with commission").
		SetStatusCode("amount_too_low_to_quote")
}

func ExchangeNotRegisteredError() pkgerrs.SingleErrorExtended {
	return pkgerrs.NotFoundError().
		SetMsgMessage("Exchange direction is not available").
		SetDevMessage("No registered exchange direction for this token pair and network").
		SetStatusCode("exchange_not_registered")
}
