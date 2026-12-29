//go:build windows

package process

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

const endedByUs = 0x51554954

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

func awaitEndByItself(
	pid int,
) bool {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(process) }()

	var code uint32
	_, waitErr := windows.WaitForSingleObject(process, windows.INFINITE)
	err = errors.Join(waitErr, windows.GetExitCodeProcess(process, &code))
	return err == nil && code != endedByUs
}

func endAlone(
	first *os.Process,
) error {
	var err error
	heldErr := first.WithHandle(func(
		handle uintptr,
	) {
		err = terminate(windows.Handle(handle))
	})
	return errors.Join(heldErr, err)
}

func endUnknown(
	first *os.Process,
) error {
	return first.Kill()
}

func terminate(
	process windows.Handle,
) error {
	self := windows.CurrentProcess()
	var ending windows.Handle
	if err := windows.DuplicateHandle(self, process, self, &ending, windows.PROCESS_TERMINATE, false, 0); err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(ending) }()
	return windows.TerminateProcess(ending, endedByUs)
}

func keepTogether(
	first domainRuntime.ProcessID,
) (release func(), err error) {
	together, err := job.Open(first)
	if err != nil {
		return func() {}, err
	}
	err = together.Take(first.PID)
	if err != nil && !hasEnded(first.PID) {
		return together.Close, err
	}
	return together.Close, nil
}
