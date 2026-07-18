package pkgerrs

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-playground/validator/v10"
)

const FieldErrorKey = "field_error"

type HttpError struct {
	HttpStatusCode int               `json:"-"`
	Errors         []HttpErrorDetail `json:"errors"`
}

type HttpErrorDetail struct {
	Dev    string `json:"dev"`
	Msg    string `json:"msg"`
	Status string `json:"status"`
	Field  string `json:"field,omitempty"`
}

type SingleError interface {
	error
	GetDevMessage() string
	GetMsgMessage() string
	GetStatusCode() string
	GetField() string
	GetHttpStatusCode() int
}

type SingleErrorExtended interface {
	SingleError
	SetStatusCode(statusCode string) SingleErrorExtended
	SetDevMessage(devMessage string) SingleErrorExtended
	SetMsgMessage(msgMessage string) SingleErrorExtended
	SetField(field string) SingleErrorExtended
	SetHttpStatusCode(httpStatusCode int) SingleErrorExtended
}

type BaseError struct {
	StatusCode     string
	HttpStatusCode int `json:"-"`
	Dev            string
	Msg            string
	Field          string
}

func (e *BaseError) Error() string {
	return e.Dev
}

func (e *BaseError) GetStatusCode() string {
	return e.StatusCode
}
func (e *BaseError) GetDevMessage() string {
	return e.Dev
}
func (e *BaseError) GetMsgMessage() string {
	return e.Msg
}
func (e *BaseError) GetField() string { return e.Field }
func (e *BaseError) GetHttpStatusCode() int {
	return e.HttpStatusCode
}

func (e *BaseError) SetStatusCode(statusCode string) SingleErrorExtended {
	e.StatusCode = statusCode
	return e
}

func (e *BaseError) SetDevMessage(devMessage string) SingleErrorExtended {
	e.Dev = devMessage
	return e
}

func (e *BaseError) SetMsgMessage(msgMessage string) SingleErrorExtended {
	e.Msg = msgMessage
	return e
}

func (e *BaseError) SetField(field string) SingleErrorExtended {
	e.Field = field
	return e
}

func (e *BaseError) SetHttpStatusCode(httpStatusCode int) SingleErrorExtended {
	e.HttpStatusCode = httpStatusCode
	return e
}

func NewHttpSingleError(err SingleError) HttpError {
	return HttpError{
		HttpStatusCode: err.GetHttpStatusCode(),
		Errors: []HttpErrorDetail{
			{
				Dev:    err.GetDevMessage(),
				Msg:    err.GetMsgMessage(),
				Status: err.GetStatusCode(),
				Field:  err.GetField(),
			},
		},
	}
}

func (e *HttpError) HttpCodeString() string {
	return fmt.Sprintf("%d", e.HttpStatusCode)
}

func (e *HttpError) ToJSONString() string {
	j, _ := json.Marshal(e)
	return string(j)
}

func NewHttpMultipleErrors(code int, errs ...SingleError) HttpError {
	err := HttpError{
		HttpStatusCode: code,
		Errors:         make([]HttpErrorDetail, 0, len(errs)),
	}
	for _, e := range errs {
		err.Errors = append(err.Errors, HttpErrorDetail{
			Dev:    e.GetDevMessage(),
			Msg:    e.GetMsgMessage(),
			Status: e.GetStatusCode(),
			Field:  e.GetField(),
		})
	}
	return err
}

type FieldError struct {
	Field string
	Msg   string
	Code  string
}

func NewValidateError(err error) HttpError {
	var fieldErrs []FieldError

	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) {
		for _, verr := range verrs {
			if verr.Field() == "" {
				continue
			}
			fieldErrs = append(fieldErrs, FieldError{
				Field: verr.Field(),
				Msg:   verr.ActualTag(),
				Code:  verr.Tag(),
			})
		}
		return NewFieldsMissingError(fieldErrs...)
	}
	return NewHttpSingleError(
		BadRequestError().
			SetDevMessage(err.Error()).
			SetStatusCode("validate_error"),
	)
}

func NewFieldsMissingError(fields ...FieldError) HttpError {
	errs := make([]SingleError, 0, len(fields))
	for _, field := range fields {
		errs = append(errs, &BaseError{
			StatusCode: cmp.Or(field.Code, FieldErrorKey),
			Dev:        field.Msg,
			Msg:        field.Msg,
			Field:      field.Field,
		})
	}

	return NewHttpMultipleErrors(http.StatusBadRequest, errs...)
}
