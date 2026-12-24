//go:build darwin || linux

package process

import (
	"os"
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
	first *os.Process,
) error {
	return first.Kill()
}
