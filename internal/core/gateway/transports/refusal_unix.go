//go:build !windows

package transports

import "syscall"

const (
	connectionRefused = syscall.ECONNREFUSED
	backlogFull       = syscall.EAGAIN
)
