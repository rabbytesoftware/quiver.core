//go:build darwin || linux

package process

import (
	"strings"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

func hold(
	_ domainRuntime.Process,
) (func(), error) {
	return func() {}, nil
}
