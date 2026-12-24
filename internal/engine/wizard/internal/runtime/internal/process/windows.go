//go:build windows

package process

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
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

func hold(
	process domainRuntime.Process,
) (func(), error) {
	held, err := job.Open(process.ProcessID)
	if err != nil {
		return func() {}, err
	}
	return held.Close, held.Take(process.PID)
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

func (p *baseProcess) endUnidentified(
	ctx context.Context,
	begun time.Time,
) error {
	pid := p.cmd.Process.Pid
	err := p.cmd.Process.Kill()
	running, unread := proclist.New().List(ctx)
	if unread != nil {
		return errors.Join(err, fmt.Errorf("process: who %d started: %w", pid, unread))
	}
	for _, child := range startedBy(pid, begun, running) {
		err = errors.Join(err, p.end(ctx, child))
	}
	return err
}

func startedBy(
	pid int,
	begun time.Time,
	running []proclist.Entry,
) []domainRuntime.Process {
	var children []domainRuntime.Process
	for _, entry := range running {
		if entry.Parent != pid || entry.StartedAt.Before(begun) {
			continue
		}
		children = append(children, domainRuntime.Process{Family: domainRuntime.Family{ProcessID: entry.ProcessID}})
	}
	return children
}
