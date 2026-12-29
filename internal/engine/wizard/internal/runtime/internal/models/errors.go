package models

import "errors"

var (
	ErrEmptyCommand   = errors.New("command cannot be empty")
	ErrInvalidTimeout = errors.New("timeout must be non-negative")
)
