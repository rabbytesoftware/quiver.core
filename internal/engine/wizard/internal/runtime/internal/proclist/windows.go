//go:build windows

package proclist

import (
	"context"
	"fmt"
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const readable = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.SYNCHRONIZE

type system struct{}

func newSystem() Proclist {
	return system{}
}

func (system) List(
	_ context.Context,
) ([]Entry, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("proclist: list: %w", err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	var entries []Entry
	row := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &row); err == nil; err = windows.Process32Next(snapshot, &row) {
		entries = appendRunning(entries, row.ProcessID)
	}
	return entries, nil
}

func (system) StartedAt(
	pid int,
) (time.Time, error) {
	if pid <= 0 || pid > math.MaxUint32 {
		return time.Time{}, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	process, err := open(uint32(pid))
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = windows.CloseHandle(process) }()

	return startOf(process)
}

func (s system) Mark(
	pid int,
) (int64, error) {
	started, err := s.StartedAt(pid)
	if err != nil {
		return 0, err
	}
	return started.UnixNano(), nil
}

func (system) SameStart(
	a time.Time,
	b time.Time,
) bool {
	return a.Equal(b)
}

func appendRunning(
	entries []Entry,
	pid uint32,
) []Entry {
	process, err := open(pid)
	if err != nil {
		return entries
	}
	defer func() { _ = windows.CloseHandle(process) }()

	path, err := pathOf(process)
	if err != nil {
		return entries
	}
	started, err := startOf(process)
	if err != nil {
		return entries
	}
	return append(entries, Entry{PID: int(pid), StartedAt: started, Path: path})
}

func open(
	pid uint32,
) (windows.Handle, error) {
	process, err := windows.OpenProcess(readable, false, pid)
	if err != nil {
		return 0, fmt.Errorf("%w: %d: %w", ErrNotRunning, pid, err)
	}
	state, err := windows.WaitForSingleObject(process, 0)
	if err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		_ = windows.CloseHandle(process)
		return 0, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	return process, nil
}

func startOf(
	process windows.Handle,
) (time.Time, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, fmt.Errorf("proclist: start: %w", err)
	}
	return time.Unix(0, created.Nanoseconds()).UTC(), nil
}

func pathOf(
	process windows.Handle,
) (string, error) {
	size := uint32(windows.MAX_LONG_PATH)
	buf := make([]uint16, size)
	if err := windows.QueryFullProcessImageName(process, 0, &buf[0], &size); err != nil {
		return "", fmt.Errorf("proclist: path: %w", err)
	}
	return windows.UTF16ToString(buf[:size]), nil
}
