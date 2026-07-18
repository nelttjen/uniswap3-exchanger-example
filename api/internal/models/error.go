package models

import (
	"errors"
	"fmt"
)

var ErrInternalServer = errors.New("internal server error")
var ErrInternalServerTodo = fmt.Errorf("%w todo", ErrInternalServer)
