//go:build darwin

package proclist

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/unix"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	zombie        = 5
	argcSize      = 4
	ownProcesses  = "kern.proc.uid"
	oneProcess    = "kern.proc.pid"
	oneGroup      = "kern.proc.pgrp"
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

func (darwin) Identify(
	pid int,
) (domainRuntime.ProcessID, error) {
	proc, err := find(pid)
	if err != nil {
		return domainRuntime.ProcessID{}, err
	}
	return identityOf(proc), nil
}

func (darwin) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	proc, err := find(process.PID)
	return err == nil && proc.Proc.P_stat != zombie && identityOf(proc) == process
}

func (d darwin) Family(
	group int,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	if group <= 0 {
		return runningOf(d, known), nil
	}
	procs, err := unix.SysctlKinfoProcSlice(oneGroup, group)
	if err != nil {
		return nil, fmt.Errorf("proclist: group %d: %w", group, err)
	}

	members := make([]member, 0, len(procs))
	for i := range procs {
		members = append(members, member{ProcessID: identityOf(&procs[i]), hasEnded: procs[i].Proc.P_stat == zombie})
	}
	if family, isOurs := familyOf(members, known); isOurs {
		return family, nil
	}
	return runningOf(d, known), nil
}

func find(
	pid int,
) (*unix.KinfoProc, error) {
	proc, err := unix.SysctlKinfoProc(oneProcess, pid)
	if err != nil || pid <= 0 {
		return nil, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	return proc, nil
}

func appendRunning(
	entries []Entry,
	proc *unix.KinfoProc,
) []Entry {
	if proc.Proc.P_stat == zombie {
		return entries
	}

	path, err := pathOf(int(proc.Proc.P_pid))
	if err != nil || !filepath.IsAbs(path) {
		return entries
	}
	return append(entries, Entry{ProcessID: identityOf(proc), StartedAt: startOf(proc), Path: path})
}

func identityOf(
	proc *unix.KinfoProc,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{
		PID:   int(proc.Proc.P_pid),
		Birth: strconv.FormatInt(startOf(proc).UnixMicro(), 10),
	}
}

func startOf(
	proc *unix.KinfoProc,
) time.Time {
	return time.Unix(proc.Proc.P_starttime.Unix())
}

func pathOf(
	pid int,
) (string, error) {
	raw, err := unix.SysctlRaw(processString, pid)
	if err != nil || len(raw) < argcSize {
		return "", fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	path, _, _ := bytes.Cut(raw[argcSize:], []byte{0})
	return string(path), nil
}
