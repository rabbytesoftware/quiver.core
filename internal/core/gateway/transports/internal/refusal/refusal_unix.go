//go:build !windows

package refusal

import "syscall"

const (
	connectionRefused = syscall.ECONNREFUSED
	backlogFull       = syscall.EAGAIN
)
