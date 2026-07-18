package dto

import (
	"regexp"
)

const (
	AuthUsernameRegexKey = "username_regex"
	AuthPasswordRegexKey = "password_regex"
)

var (
	AuthUsernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_\-.]+$`)
	AuthPasswordRegex = regexp.MustCompile(`^[a-zA-Z0-9!@#\\$%^&*()_\-+=\[\]{}|:;"'<>,.?/]+$`)
)
