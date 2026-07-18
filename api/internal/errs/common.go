package errs

import (
	pkgerrs "api/pkg/errors"
)

func NetworkNotRegisteredError() pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetMsgMessage("Network not registered").
		SetDevMessage("Network not registered").
		SetStatusCode("network_not_registered")
}
