//go:build darwin

package proclist

import (
	"bytes"
	"context"
	"errors"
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

func (darwin) BeganAt(
	pid int,
) (time.Time, error) {
	proc, err := find(pid)
	if err != nil {
		return time.Time{}, err
	}
	if proc.Proc.P_stat == zombie {
		return time.Time{}, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	return startOf(proc), nil
}

func (d darwin) TakenSince(
	pid int,
) (time.Time, error) {
	return d.BeganAt(pid)
}

func (darwin) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	proc, err := find(process.PID)
	return err == nil && proc.Proc.P_stat != zombie && identityOf(proc) == process
}

func (darwin) Successors(
	process domainRuntime.Process,
) ([]domainRuntime.ProcessID, error) {
	if process.Group <= 0 {
		return nil, nil
	}
	booted, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return nil, fmt.Errorf("proclist: when the machine started: %w", err)
	}
	isOfAnotherStart := !beganAfter(process.FirstOne(), domainRuntime.ProcessID{Birth: strconv.FormatInt(time.Unix(booted.Unix()).UnixMicro(), 10)})
	if isOfAnotherStart {
		return nil, nil
	}
	members, err := membersOf(process.Group)
	if err != nil {
		return nil, err
	}
	return successorsOf(members, process.FirstOne()), nil
}

func membersOf(
	group int,
) ([]member, error) {
	procs, err := unix.SysctlKinfoProcSlice(oneGroup, group)
	if err != nil {
		return nil, fmt.Errorf("proclist: group %d: %w", group, err)
	}
	members := make([]member, 0, len(procs))
	for i := range procs {
		members = append(members, member{ProcessID: identityOf(&procs[i]), hasEnded: procs[i].Proc.P_stat == zombie})
	}
	return members, nil
}

func beganAfter(
	one domainRuntime.ProcessID,
	other domainRuntime.ProcessID,
) bool {
	began, err := strconv.ParseInt(one.Birth, 10, 64)
	otherBegan, otherErr := strconv.ParseInt(other.Birth, 10, 64)
	return errors.Join(err, otherErr) == nil && began >= otherBegan
}

func (d darwin) Family(
	process domainRuntime.Process,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	group := process.Group
	if group <= 0 {
		return runningOf(d, known), nil
	}
	members, err := membersOf(group)
	if err != nil {
		return nil, err
	}
	if family, isOurs := familyOf(members, known); isOurs {
		return family, nil
	}
	return runningOf(d, known), nil
}

func (darwin) Describe(
	processes []domainRuntime.ProcessID,
) []Entry {
	entries := make([]Entry, 0, len(processes))
	for _, process := range processes {
		proc, err := find(process.PID)
		if err != nil || proc.Proc.P_stat == zombie || identityOf(proc) != process {
			continue
		}
		entries = append(entries, entryOf(proc))
	}
	return entries
}

func find(
	pid int,
) (*unix.KinfoProc, error) {
	proc, err := unix.SysctlKinfoProc(oneProcess, pid)
	if pid <= 0 || errors.Is(err, unix.EIO) || errors.Is(err, unix.ESRCH) {
		return nil, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	if err != nil {
		return nil, fmt.Errorf("proclist: read %d: %w", pid, err)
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

	entry := entryOf(proc)
	if !filepath.IsAbs(entry.Path) {
		return entries
	}
	return append(entries, entry)
}

func entryOf(
	proc *unix.KinfoProc,
) Entry {
	path, err := pathOf(int(proc.Proc.P_pid))
	if err != nil {
		path = ""
	}
	return Entry{
		ProcessID: identityOf(proc),
		Parent:    int(proc.Eproc.Ppid),
		Name:      unix.ByteSliceToString(proc.Proc.P_comm[:]),
		StartedAt: startOf(proc),
		Path:      path,
	}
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
	if program := programOf(pid); program != "" {
		return program, nil
	}
	raw, err := unix.SysctlRaw(processString, pid)
	if err != nil || len(raw) < argcSize {
		return "", fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	path, _, _ := bytes.Cut(raw[argcSize:], []byte{0})
	return string(path), nil
}
