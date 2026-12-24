//go:build darwin

package proclist

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

const (
	zombie        = 5
	argcSize      = 4
	ownProcesses  = "kern.proc.uid"
	oneProcess    = "kern.proc.pid"
	processString = "kern.procargs2"
)

type darwin struct{}

func newSystem() Proclist {
	return darwin{}
}

func (darwin) List(
	_ context.Context,
) ([]Entry, error) {
	procs, err := unix.SysctlKinfoProcSlice(ownProcesses, os.Getuid())
	if err != nil {
		return nil, fmt.Errorf("proclist: list: %w", err)
	}

	entries := make([]Entry, 0, len(procs))
	for i := range procs {
		entries = appendRunning(entries, &procs[i])
	}
	return entries, nil
}

func (darwin) StartedAt(
	pid int,
) (time.Time, error) {
	proc, err := unix.SysctlKinfoProc(oneProcess, pid)
	if err != nil || proc.Proc.P_stat == zombie {
		return time.Time{}, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	return startOf(proc), nil
}

func (d darwin) Mark(
	pid int,
) (int64, error) {
	started, err := d.StartedAt(pid)
	if err != nil {
		return 0, err
	}
	return started.UnixNano(), nil
}

func (darwin) SameStart(
	a time.Time,
	b time.Time,
) bool {
	return a.Equal(b)
}

func appendRunning(
	entries []Entry,
	proc *unix.KinfoProc,
) []Entry {
	if proc.Proc.P_stat == zombie {
		return entries
	}

	pid := int(proc.Proc.P_pid)
	path, err := pathOf(pid)
	if err != nil {
		return entries
	}
	return append(entries, Entry{PID: pid, StartedAt: startOf(proc), Path: path})
}

func startOf(
	proc *unix.KinfoProc,
) time.Time {
	return time.Unix(proc.Proc.P_starttime.Unix()).UTC()
}

func pathOf(
	pid int,
) (string, error) {
	raw, err := unix.SysctlRaw(processString, pid)
	if err != nil {
		return "", fmt.Errorf("proclist: path of %d: %w", pid, err)
	}
	if len(raw) < argcSize {
		return "", fmt.Errorf("proclist: path of %d: %w", pid, ErrNotRunning)
	}
	path, _, _ := bytes.Cut(raw[argcSize:], []byte{0})
	return string(path), nil
}
