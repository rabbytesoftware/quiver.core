//go:build windows

package proclist

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const readable = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.SYNCHRONIZE

type system struct{}

func newSystem() Proclist {
	return system{}
}

func (system) List(
	_ context.Context,
) ([]Entry, error) {
	rows, err := table()
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(rows))
	buf := make([]uint16, windows.MAX_LONG_PATH)
	for _, row := range rows {
		entries = appendRunning(entries, int(row.ProcessID), buf)
	}
	return entries, nil
}

func (system) Identify(
	pid int,
) (domainRuntime.ProcessID, error) {
	process, err := open(pid)
	if err != nil {
		return domainRuntime.ProcessID{}, err
	}
	defer func() { _ = windows.CloseHandle(process) }()

	started, err := startOf(process)
	if err != nil {
		return domainRuntime.ProcessID{}, err
	}
	return identityOf(pid, started), nil
}

func (system) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	held, err := open(process.PID)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(held) }()

	started, err := startOf(held)
	return err == nil && identityOf(process.PID, started) == process && !hasEnded(held)
}

func (system) Family(
	_ int,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	rows, err := table()
	if err != nil {
		return nil, err
	}

	f := newFamily(rows)
	for _, process := range known {
		f.add(process.PID, isProcess(process))
	}
	for _, process := range known {
		if err := f.addJobOf(process); err != nil {
			return nil, err
		}
	}
	return f.members, nil
}

func table() ([]windows.ProcessEntry32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("proclist: list: %w", err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	var rows []windows.ProcessEntry32
	row := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &row); err == nil; err = windows.Process32Next(snapshot, &row) {
		rows = append(rows, row)
	}
	return rows, nil
}

func appendRunning(
	entries []Entry,
	pid int,
	buf []uint16,
) []Entry {
	process, err := open(pid)
	if err != nil {
		return entries
	}
	defer func() { _ = windows.CloseHandle(process) }()

	path, err := pathOf(process, buf)
	if err != nil || hasEnded(process) {
		return entries
	}
	started, err := startOf(process)
	if err != nil {
		return entries
	}
	return append(entries, Entry{ProcessID: identityOf(pid, started), StartedAt: started, Path: path})
}

func identityOf(
	pid int,
	started time.Time,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{PID: pid, Birth: strconv.FormatInt(started.UnixNano(), 10)}
}

func open(
	pid int,
) (windows.Handle, error) {
	if pid <= 0 || pid > math.MaxUint32 {
		return 0, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	process, err := windows.OpenProcess(readable, false, uint32(pid))
	if err != nil {
		return 0, fmt.Errorf("%w: %d: %w", ErrNotRunning, pid, err)
	}
	return process, nil
}

func hasEnded(
	process windows.Handle,
) bool {
	state, err := windows.WaitForSingleObject(process, 0)
	return err != nil || state != uint32(windows.WAIT_TIMEOUT)
}

func startOf(
	process windows.Handle,
) (time.Time, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, fmt.Errorf("proclist: start: %w", err)
	}
	return time.Unix(0, created.Nanoseconds()), nil
}

func pathOf(
	process windows.Handle,
	buf []uint16,
) (string, error) {
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(process, 0, &buf[0], &size); err != nil {
		return "", fmt.Errorf("proclist: path: %w", err)
	}
	return windows.UTF16ToString(buf[:size]), nil
}
