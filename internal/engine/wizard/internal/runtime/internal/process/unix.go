//go:build darwin || linux

package process

import (
	"os"
	"strings"
	"syscall"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

const (
	posixShell  = "sh"
	lineFollows = "-c"
)

func argsOf(
	config *models.Config,
) []string {
	if !config.ShellWrap {
		return config.Command
	}
	return []string{posixShell, lineFollows, strings.Join(config.Command, " ")}
}

func attributesOf(
	_ *models.Config,
) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

func endAlone(
	first *os.Process,
) error {
	return first.Kill()
}

func endUnknown(
	first *os.Process,
) error {
	if err := syscall.Kill(-first.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return first.Kill()
}

func keepTogether(
	_ domainRuntime.ProcessID,
) (release func(), err error) {
	return func() {}, nil
}
