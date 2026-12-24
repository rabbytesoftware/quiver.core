//go:build linux

package proclist

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	procFolder  = "/proc"
	bootFile    = "sys/kernel/random/boot_id"
	statFile    = "stat"
	firstNumber = "1"
	bootLine    = "\nbtime "
)

type linux struct {
	table fs.FS
}

func newSystem() Proclist {
	return linux{table: os.DirFS(procFolder)}
}

func (l linux) List(
	_ context.Context,
) ([]Entry, error) {
	boot, names, err := l.processes()
	if err != nil {
		return nil, fmt.Errorf("proclist: list: %w", err)
	}

	entries := make([]Entry, 0, len(names))
	for _, name := range names {
		entries = l.appendRunning(entries, name, boot)
	}
	return entries, nil
}

func (l linux) Identify(
	pid int,
) (domainRuntime.ProcessID, error) {
	boot, err := l.boot()
	if err != nil {
		return domainRuntime.ProcessID{}, err
	}
	found, err := l.statOf(strconv.Itoa(pid))
	if err != nil {
		return domainRuntime.ProcessID{}, err
	}
	return found.identity(boot), nil
}

func (l linux) BeganAt(
	pid int,
) (time.Time, error) {
	found, err := l.statOf(strconv.Itoa(pid))
	if err != nil {
		return time.Time{}, err
	}
	if found.hasEnded {
		return time.Time{}, fmt.Errorf("%w: %d", ErrNotRunning, pid)
	}
	booted, err := l.bootedAt()
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(booted, found.startedAt().UnixNano()), nil
}

func (l linux) TakenSince(
	_ int,
) (time.Time, error) {
	booted, err := l.bootedAt()
	if err != nil {
		return time.Time{}, err
	}
	first, err := l.statOf(firstNumber)
	if err != nil {
		return time.Unix(booted, 0), nil
	}
	return time.Unix(booted, first.startedAt().UnixNano()), nil
}

func (l linux) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	boot, bootErr := l.boot()
	found, err := l.statOf(strconv.Itoa(process.PID))
	return errors.Join(bootErr, err) == nil && !found.hasEnded && found.identity(boot) == process
}

func (l linux) Successors(
	process domainRuntime.Process,
) ([]domainRuntime.ProcessID, error) {
	if process.Group <= 0 {
		return nil, nil
	}
	first := process.FirstOne()
	if l.isOfAnEarlierStart(first) {
		return nil, nil
	}
	members, err := l.membersOf(process.Group)
	if err != nil {
		return nil, fmt.Errorf("proclist: group %d: %w", process.Group, err)
	}
	return successorsOf(members, first), nil
}

func (l linux) isOfAnEarlierStart(
	process domainRuntime.ProcessID,
) bool {
	boot, bootErr := l.boot()
	firstOfAll, err := l.statOf(firstNumber)
	return errors.Join(bootErr, err) == nil && !beganAfter(process, firstOfAll.identity(boot))
}

func (l linux) Family(
	process domainRuntime.Process,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	if process.Group <= 0 {
		return runningOf(l, known), nil
	}
	members, err := l.membersOf(process.Group)
	if err != nil {
		return nil, fmt.Errorf("proclist: group %d: %w", process.Group, err)
	}
	if family, isOurs := familyOf(members, known); isOurs {
		return family, nil
	}
	return runningOf(l, known), nil
}

func (l linux) Describe(
	processes []domainRuntime.ProcessID,
) []Entry {
	boot, err := l.boot()
	if err != nil {
		return nil
	}
	entries := make([]Entry, 0, len(processes))
	for _, process := range processes {
		entry, err := l.entryOf(strconv.Itoa(process.PID), boot)
		if err != nil || entry.ProcessID != process {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

func (l linux) membersOf(
	group int,
) ([]member, error) {
	boot, names, err := l.processes()
	if err != nil {
		return nil, err
	}

	var members []member
	for _, name := range names {
		found, err := l.statOf(name)
		if err != nil || found.group != group {
			continue
		}
		members = append(members, member{ProcessID: found.identity(boot), hasEnded: found.hasEnded})
	}
	return members, nil
}

func (l linux) processes() (string, []string, error) {
	boot, err := l.boot()
	if err != nil {
		return "", nil, err
	}
	folders, err := fs.ReadDir(l.table, ".")
	if err != nil {
		return "", nil, err
	}

	names := make([]string, 0, len(folders))
	for _, folder := range folders {
		if _, err := strconv.Atoi(folder.Name()); err != nil {
			continue
		}
		names = append(names, folder.Name())
	}
	return boot, names, nil
}

func (l linux) appendRunning(
	entries []Entry,
	name string,
	boot string,
) []Entry {
	entry, err := l.entryOf(name, boot)
	if err != nil || entry.Path == "" {
		return entries
	}
	return append(entries, entry)
}

func (l linux) entryOf(
	name string,
	boot string,
) (Entry, error) {
	program, err := fs.ReadLink(l.table, path.Join(name, "exe"))
	if err != nil {
		program = ""
	}
	found, err := l.statOf(name)
	if err != nil {
		return Entry{}, err
	}
	if found.hasEnded {
		return Entry{}, fmt.Errorf("%w: %s", ErrNotRunning, name)
	}
	return Entry{
		ProcessID: found.identity(boot),
		Parent:    found.parent,
		Name:      found.name,
		StartedAt: found.startedAt(),
		Path:      program,
	}, nil
}

func (l linux) boot() (string, error) {
	raw, err := fs.ReadFile(l.table, bootFile)
	if err != nil {
		return "", fmt.Errorf("proclist: which start of the machine this is: %w", err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (l linux) bootedAt() (int64, error) {
	raw, err := fs.ReadFile(l.table, statFile)
	if err != nil {
		return 0, fmt.Errorf("proclist: when the machine started: %w", err)
	}
	_, after, _ := bytes.Cut(raw, []byte(bootLine))
	line, _, _ := bytes.Cut(after, []byte("\n"))
	booted, err := strconv.ParseInt(string(line), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("proclist: when the machine started: %w", err)
	}
	return booted, nil
}

func (l linux) statOf(
	name string,
) (stat, error) {
	raw, err := fs.ReadFile(l.table, path.Join(name, statFile))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return stat{}, fmt.Errorf("%w: %s", ErrNotRunning, name)
	}
	if err != nil {
		return stat{}, fmt.Errorf("proclist: read %s: %w", name, err)
	}

	opened, closed := bytes.IndexByte(raw, '('), bytes.LastIndexByte(raw, ')')
	fields := strings.Fields(string(raw[closed+1:]))
	if opened < 0 || closed < opened || len(fields) <= startField {
		return stat{}, fmt.Errorf("%w: %s", errUnreadable, name)
	}
	found, err := newStat(name, fields)
	found.name = string(raw[opened+1 : closed])
	return found, err
}
