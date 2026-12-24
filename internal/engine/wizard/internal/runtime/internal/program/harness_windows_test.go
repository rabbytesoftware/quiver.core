//go:build windows

package program_test

import "syscall"

func ofItsOwn() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}
