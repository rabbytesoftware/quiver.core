//go:build windows

package tree

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	endWaitMilliseconds = 5_000
	endedExitCode       = 1
)

type program struct {
	pid       uint32
	handle    windows.Handle
	startedAt int64
}

func Kill(
	pid int,
) error {
	root, err := open(uint32(pid))
	if err != nil {
		return err
	}
	return root.endWithChildren()
}

func open(
	pid uint32,
) (program, error) {
	const access = windows.PROCESS_TERMINATE | windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.SYNCHRONIZE
	handle, err := windows.OpenProcess(access, false, pid)
	if err != nil {
		return program{}, fmt.Errorf("open program %d: %w", pid, err)
	}

	var started, ended, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &started, &ended, &kernel, &user); err != nil {
		return program{}, errors.Join(fmt.Errorf("start time of program %d: %w", pid, err), windows.CloseHandle(handle))
	}
	return program{pid: pid, handle: handle, startedAt: started.Nanoseconds()}, nil
}

func (p program) endWithChildren() (err error) {
	defer func() { err = errors.Join(err, windows.CloseHandle(p.handle)) }()

	failures := []error{p.end()}
	children, err := p.children()
	failures = append(failures, err)
	for _, child := range children {
		failures = append(failures, child.endWithChildren())
	}
	return errors.Join(failures...)
}

func (p program) end() error {
	refused := windows.TerminateProcess(p.handle, endedExitCode)
	state, err := windows.WaitForSingleObject(p.handle, endWaitMilliseconds)
	if err != nil {
		return fmt.Errorf("wait for program %d: %w", p.pid, err)
	}
	if state != windows.WAIT_OBJECT_0 {
		return errors.Join(fmt.Errorf("program %d is still running", p.pid), refused)
	}
	return nil
}

func (p program) children() (children []program, err error) {
	var listedAt windows.Filetime
	windows.GetSystemTimePreciseAsFileTime(&listedAt)
	pids, err := pidsStartedBy(p.pid)

	failures := []error{err}
	for _, pid := range pids {
		child, err := open(pid)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			continue
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !p.isParentOf(child, listedAt.Nanoseconds()) {
			failures = append(failures, windows.CloseHandle(child.handle))
			continue
		}
		children = append(children, child)
	}
	return children, errors.Join(failures...)
}

func (p program) isParentOf(
	child program,
	listedAt int64,
) bool {
	return p.startedAt <= child.startedAt && child.startedAt <= listedAt
}

func pidsStartedBy(
	parent uint32,
) (pids []uint32, err error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("list programs: %w", err)
	}
	defer func() { err = errors.Join(err, windows.CloseHandle(snapshot)) }()

	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	next := windows.Process32First(snapshot, &entry)
	for next == nil {
		if entry.ParentProcessID == parent {
			pids = append(pids, entry.ProcessID)
		}
		next = windows.Process32Next(snapshot, &entry)
	}
	if !errors.Is(next, windows.ERROR_NO_MORE_FILES) {
		return pids, fmt.Errorf("list programs: %w", next)
	}
	return pids, nil
}
