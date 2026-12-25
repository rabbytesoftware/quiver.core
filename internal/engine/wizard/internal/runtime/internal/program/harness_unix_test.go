//go:build darwin || linux

package program_test

import (
	"syscall"
	"testing"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func ofItsOwn() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func hold(
	*testing.T,
	domainRuntime.ProcessID,
) {
}
