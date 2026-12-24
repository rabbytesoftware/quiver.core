package router

import "errors"

var (
	ErrRefused      = errors.New("netbridge: no router did what was asked")
	ErrRefusedAgain = errors.New("netbridge: no router closed the port yet")
	errNoneFound    = errors.New("no router found")
)
