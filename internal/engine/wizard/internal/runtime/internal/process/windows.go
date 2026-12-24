//go:build windows

package process

import (
	"fmt"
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

func awaitFirst(
	pid int,
) error {
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("process: open %d: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(process) }()

	if _, err := windows.WaitForSingleObject(process, windows.INFINITE); err != nil {
		return fmt.Errorf("process: wait for %d: %w", pid, err)
	}
	return nil
}

func hasEnded(
	pid int,
) bool {
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(process) }()

	state, err := windows.WaitForSingleObject(process, 0)
	return err == nil && state == windows.WAIT_OBJECT_0
}
