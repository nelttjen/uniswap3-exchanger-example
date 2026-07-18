package errs

import (
	"fmt"

	pkgerrs "api/pkg/errors"
)

func AuthHeaderMissingError(headerKey string, authScheme string) pkgerrs.SingleErrorExtended {
	return pkgerrs.UnauthorizedError().
		SetDevMessage(fmt.Sprintf("Missing '%s' header with '%s' authentication scheme", headerKey, authScheme)).
		SetStatusCode("auth_header_missing")
}

func InvalidTokenError() pkgerrs.SingleErrorExtended {
	return pkgerrs.UnauthorizedError().
		SetDevMessage("Invalid token").
		SetMsgMessage("Please login again on login page.").
		SetStatusCode("invalid_token")
}

func TokenExpiredError() pkgerrs.SingleErrorExtended {
	return pkgerrs.UnauthorizedError().
		SetDevMessage("Token expired").
		SetMsgMessage("Your session has expired. Please login again.").
		SetStatusCode("token_expired")
}

func TokenVersionTooLowError() pkgerrs.SingleErrorExtended {
	return pkgerrs.UnauthorizedError().
		SetDevMessage("Token version too low").
		SetMsgMessage("Your session has expired. Please login again.").
		SetStatusCode("token_version_too_low")
}

func InvalidEmailOrPasswordError() pkgerrs.SingleErrorExtended {
	return pkgerrs.BadRequestError().
		SetDevMessage("User not found or password does not match").
		SetMsgMessage("User not found").
		SetStatusCode("invalid_email_or_password")
}

func TokenCreationError() pkgerrs.SingleErrorExtended {
	return pkgerrs.InternalServerError().
		SetDevMessage("Token creation error").
		SetMsgMessage("Token creation error").
		SetStatusCode("token_creation_error")
}

func NotEnoughPrivilegesError() pkgerrs.SingleErrorExtended {
	return pkgerrs.ForbiddenError().
		SetDevMessage("Not enough privileges").
		SetMsgMessage("Not enough privileges").
		SetStatusCode("not_enough_privileges")
}

func EmailTakenError() pkgerrs.SingleErrorExtended {
	return pkgerrs.ConflictError().
		SetDevMessage("Email already taken").
		SetMsgMessage("Email already taken").
		SetStatusCode("email_taken")
}

func UsernameTakenError() pkgerrs.SingleErrorExtended {
	return pkgerrs.ConflictError().
		SetDevMessage("Username already taken").
		SetMsgMessage("Username already taken").
		SetStatusCode("username_taken")
}

func UserNotFoundError() pkgerrs.SingleErrorExtended {
	return pkgerrs.NotFoundError().
		SetDevMessage("User not found").
		SetMsgMessage("User with this email not found").
		SetStatusCode("user_not_found")
}
