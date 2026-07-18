package pkgerrs

import (
	"net/http"
)

// 400 errors

func BadRequestError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("bad_request").
		SetDevMessage("Bad request").
		SetMsgMessage("Bad request").
		SetHttpStatusCode(http.StatusBadRequest)
}

func UnauthorizedError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("unauthorized").
		SetDevMessage("Unauthorized").
		SetMsgMessage("Unauthorized").
		SetHttpStatusCode(http.StatusUnauthorized)
}

func ForbiddenError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("forbidden").
		SetDevMessage("Forbidden").
		SetMsgMessage("Forbidden").
		SetHttpStatusCode(http.StatusForbidden)
}

func NotFoundError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("not_found").
		SetDevMessage("Not found").
		SetMsgMessage("Not found").
		SetHttpStatusCode(http.StatusNotFound)
}

func NotAcceptableError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("not_acceptable").
		SetDevMessage("Not acceptable").
		SetMsgMessage("Not acceptable").
		SetHttpStatusCode(http.StatusNotAcceptable)
}

func TimeoutError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("timeout").
		SetDevMessage("Timeout").
		SetMsgMessage("Timeout").
		SetHttpStatusCode(http.StatusRequestTimeout)
}

func ConflictError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("conflict").
		SetDevMessage("Conflict").
		SetMsgMessage("Conflict").
		SetHttpStatusCode(http.StatusConflict)
}

func TooManyRequestsError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("too_many_requests").
		SetDevMessage("Too many requests").
		SetMsgMessage("Too many requests").
		SetHttpStatusCode(http.StatusTooManyRequests)
}

// 500 errors

func InternalServerError() SingleErrorExtended {
	return new(BaseError).
		SetStatusCode("internal_server_error").
		SetDevMessage("Internal server error").
		SetMsgMessage("Internal server error").
		SetHttpStatusCode(http.StatusInternalServerError)
}

func NotImplementedError() SingleErrorExtended {
	return new(BaseError).
		SetDevMessage("Not implemented").
		SetMsgMessage("Not implemented").
		SetStatusCode("not_implemented").
		SetHttpStatusCode(http.StatusNotImplemented)
}

func ServiceUnavailableError() SingleErrorExtended {
	return new(BaseError).
		SetDevMessage("Service unavailable").
		SetMsgMessage("Service unavailable").
		SetStatusCode("service_unavailable").
		SetHttpStatusCode(http.StatusServiceUnavailable)
}

func GoneError() SingleErrorExtended {
	return new(BaseError).
		SetDevMessage("Gone").
		SetMsgMessage("Gone").
		SetStatusCode("gone").
		SetHttpStatusCode(http.StatusGone)
}

func EndpointDeprecatedError(msg string, devMessage string) SingleErrorExtended {
	return new(BaseError).
		SetHttpStatusCode(http.StatusGone). // 410 Gone
		SetDevMessage(devMessage).
		SetMsgMessage(msg).
		SetStatusCode("endpoint_deprecated")
}
