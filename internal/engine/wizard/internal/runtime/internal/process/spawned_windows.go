//go:build windows

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	jobList       = 0x0002000D
	attributes    = 2
	alwaysFlagged = windows.CREATE_SUSPENDED | windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT
)

type spawned struct {
	process *os.Process
	thread  windows.Handle
}

func spawn(
	cmd *exec.Cmd,
	inside windows.Handle,
) (*spawned, error) {
	given, err := streamsOf(cmd)
	if err != nil {
		return nil, err
	}
	defer given.close()
	list, err := windows.NewProcThreadAttributeList(attributes)
	if err != nil {
		return nil, fmt.Errorf("process: attributes: %w", err)
	}
	defer list.Delete()
	jobs, size := []windows.Handle{inside}, unsafe.Sizeof(inside)
	err = errors.Join(
		list.Update(jobList, unsafe.Pointer(&jobs[0]), size),
		list.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&given.handles[0]), uintptr(len(given.handles))*size),
	)
	if err != nil {
		return nil, fmt.Errorf("process: attributes: %w", err)
	}

	info := &windows.StartupInfoEx{ProcThreadAttributeList: list.List()}
	info.Cb, info.Flags = uint32(unsafe.Sizeof(*info)), windows.STARTF_USESTDHANDLES
	info.StdInput, info.StdOutput, info.StdErr = given.handles[0], given.handles[1], given.handles[2]
	return create(cmd, info)
}

func create(
	cmd *exec.Cmd,
	info *windows.StartupInfoEx,
) (*spawned, error) {
	environment, blockErr := environmentBlock(cmd.Environ())
	place, placeErr := filepath.Abs(cmd.Dir)
	image, imageErr := windows.UTF16PtrFromString(imageOf(cmd, place))
	line, lineErr := windows.UTF16PtrFromString(lineOf(cmd))
	folder, folderErr := windows.UTF16PtrFromString(place)
	if err := errors.Join(cmd.Err, blockErr, placeErr, imageErr, lineErr, folderErr); err != nil {
		return nil, err
	}

	var made windows.ProcessInformation
	err := windows.CreateProcess(image, line, nil, nil, true, cmd.SysProcAttr.CreationFlags|alwaysFlagged,
		&environment[0], folder, &info.StartupInfo, &made)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cmd.Path, err)
	}
	defer func() { _ = windows.CloseHandle(made.Process) }()
	process, err := os.FindProcess(int(made.ProcessId))
	if err != nil {
		return nil, errors.Join(err, windows.CloseHandle(made.Thread))
	}
	return &spawned{process: process, thread: made.Thread}, nil
}

func imageOf(
	cmd *exec.Cmd,
	place string,
) string {
	if filepath.IsAbs(cmd.Path) {
		return cmd.Path
	}
	return filepath.Join(place, cmd.Path)
}

func lineOf(
	cmd *exec.Cmd,
) string {
	if cmd.SysProcAttr.CmdLine != "" {
		return cmd.SysProcAttr.CmdLine
	}
	return windows.ComposeCommandLine(cmd.Args)
}
