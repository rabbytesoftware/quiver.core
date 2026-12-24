//go:build windows

package process

import (
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func argsOf(
	config *models.Config,
) []string {
	if !config.ShellWrap {
		return config.Command
	}
	return []string{windowsShell, windowsShellFlag, strings.Join(config.Command, " ")}
}

func attributesOf(
	config *models.Config,
) *syscall.SysProcAttr {
	attributes := &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if config.ShellWrap {
		attributes.CmdLine = windowsShellCommandLine(config.Command)
	}
	return attributes
}
