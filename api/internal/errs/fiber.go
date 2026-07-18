package errs

import (
	"fmt"

	pkgerrs "api/pkg/errors"

	"github.com/gofiber/fiber/v2"
)

// NewHttpSingleError just an anchor function to remove import.
func NewHttpSingleError(err pkgerrs.SingleError) pkgerrs.HttpError {
	return pkgerrs.NewHttpSingleError(err)
}

// NewValidateError also anchor
func NewValidateError(err error) pkgerrs.HttpError {
	return pkgerrs.NewValidateError(err)
}

func SendErrorFiber(c *fiber.Ctx, httperr pkgerrs.SingleError) error {
	return SendErrorFiberStruct(c, pkgerrs.NewHttpSingleError(httperr))
}

func SendErrorFiberStruct(c *fiber.Ctx, httpErr pkgerrs.HttpError) error {
	c.Status(httpErr.HttpStatusCode)
	return c.JSON(httpErr)
}

func FiberParseError() pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetDevMessage("Invalid JSON input").
		SetMsgMessage("Invalid JSON input").
		SetStatusCode("invalid_json")
}

func FiberQueryParseError() pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetDevMessage("Invalid query input").
		SetMsgMessage("Invalid query input").
		SetStatusCode("invalid_query")
}

func RespondInternal(c *fiber.Ctx) error {
	return SendErrorFiber(c, pkgerrs.InternalServerError())
}

func FiberPathParamMissingError(param string) pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetDevMessage(fmt.Sprintf("Missing '%s' path parameter", param)).
		SetMsgMessage(fmt.Sprintf("Missing '%s' path parameter", param)).
		SetStatusCode("path_param_missing")
}

func FiberPathParamTypeError(param string, expectedType string) pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetDevMessage(fmt.Sprintf("Invalid '%s' path parameter type, expected '%s'", param, expectedType)).
		SetMsgMessage(fmt.Sprintf("Invalid '%s' path parameter type, expected '%s'", param, expectedType)).
		SetStatusCode("path_param_type_error")
}
