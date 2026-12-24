//go:build windows

package proclist

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	readable    = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.SYNCHRONIZE
	stillActive = 259
)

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
		entries = appendRunning(entries, row, buf)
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

func (system) BeganAt(
	pid int,
) (time.Time, error) {
	process, err := openWith(windows.PROCESS_QUERY_LIMITED_INFORMATION, pid)
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = windows.CloseHandle(process) }()

	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil {
		return time.Time{}, fmt.Errorf("proclist: whether %d has ended: %w", pid, err)
	}
	if code != stillActive || isOver(pid) {
		return time.Time{}, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	return startOf(process)
}

func isOver(
	pid int,
) bool {
	process, err := open(pid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(process) }()
	return hasEnded(process)
}

func (s system) TakenSince(
	pid int,
) (time.Time, error) {
	return s.BeganAt(pid)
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

func (system) Successors(
	domainRuntime.Process,
) ([]domainRuntime.ProcessID, error) {
	return nil, nil
}

func (system) Family(
	process domainRuntime.Process,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	rows, err := table()
	if err != nil {
		return nil, err
	}

	f := newFamily(rows)
	for _, one := range known {
		f.add(one.PID, isProcess(one))
	}
	if err := f.addJobOf(process.FirstOne()); err != nil {
		return nil, err
	}
	return f.members, nil
}

func (system) Describe(
	processes []domainRuntime.ProcessID,
) []Entry {
	rows, err := table()
	if err != nil {
		return nil
	}

	entries := make([]Entry, 0, len(processes))
	buf := make([]uint16, windows.MAX_LONG_PATH)
	for _, row := range rows {
		if !slices.ContainsFunc(processes, isNumbered(int(row.ProcessID))) {
			continue
		}
		entry, err := entryOf(row, buf)
		if err != nil || !slices.Contains(processes, entry.ProcessID) {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

func isNumbered(
	pid int,
) func(
	process domainRuntime.ProcessID,
) bool {
	return func(
		process domainRuntime.ProcessID,
	) bool {
		return process.PID == pid
	}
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
	row windows.ProcessEntry32,
	buf []uint16,
) []Entry {
	entry, err := entryOf(row, buf)
	if err != nil || entry.Path == "" {
		return entries
	}
	return append(entries, entry)
}

func entryOf(
	row windows.ProcessEntry32,
	buf []uint16,
) (Entry, error) {
	pid := int(row.ProcessID)
	process, err := open(pid)
	if err != nil {
		return Entry{}, err
	}
	defer func() { _ = windows.CloseHandle(process) }()

	started, err := startOf(process)
	if err != nil {
		return Entry{}, err
	}
	if hasEnded(process) {
		return Entry{}, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	path, err := pathOf(process, buf)
	if err != nil {
		path = ""
	}
	return Entry{
		ProcessID: identityOf(pid, started),
		Parent:    int(row.ParentProcessID),
		Name:      windows.UTF16ToString(row.ExeFile[:]),
		StartedAt: started,
		Path:      path,
	}, nil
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
	return openWith(readable, pid)
}

func openWith(
	access uint32,
	pid int,
) (windows.Handle, error) {
	if pid <= 0 || pid > math.MaxUint32 {
		return 0, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	process, err := windows.OpenProcess(access, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return 0, fmt.Errorf("%w: %d: %w", ErrNotRunning, pid, err)
	}
	if err != nil {
		return 0, fmt.Errorf("proclist: open %d: %w", pid, err)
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
