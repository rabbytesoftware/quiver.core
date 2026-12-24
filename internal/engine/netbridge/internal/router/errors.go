package router

import "errors"

var (
	ErrRefused   = errors.New("netbridge: no router did what was asked")
	errNoneFound = errors.New("no router found")
)
