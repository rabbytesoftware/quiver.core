//go:build darwin || linux

package process

import (
	"strings"
	"syscall"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func argsOf(
	config *models.Config,
) []string {
	if !config.ShellWrap {
		return config.Command
	}
	return []string{"sh", "-c", strings.Join(config.Command, " ")}
}

func attributesOf(
	_ *models.Config,
) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

func endAlone(
	pid int,
) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}
