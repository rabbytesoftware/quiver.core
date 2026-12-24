//go:build darwin || linux

package program_test

import "syscall"

func ofItsOwn() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}
