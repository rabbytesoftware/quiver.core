package netbridge

import "errors"

var (
	ErrNoPortAvailable = errors.New("netbridge: no available port found")
	ErrPortOutOfRange  = errors.New("netbridge: port out of valid range")
	ErrBuildFailed     = errors.New("netbridge: failed to build netbridge")
	ErrStopped         = errors.New("netbridge: no router is asked any more")
)
