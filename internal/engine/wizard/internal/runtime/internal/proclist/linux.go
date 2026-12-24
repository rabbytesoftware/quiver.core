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

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	procFolder = "/proc"
	bootFile   = "sys/kernel/random/boot_id"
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

func (l linux) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	boot, bootErr := l.boot()
	found, err := l.statOf(strconv.Itoa(process.PID))
	return errors.Join(bootErr, err) == nil && !found.hasEnded && found.identity(boot) == process
}

func (l linux) Family(
	group int,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	if group <= 0 {
		return runningOf(l, known), nil
	}
	members, err := l.membersOf(group)
	if err != nil {
		return nil, fmt.Errorf("proclist: group %d: %w", group, err)
	}
	if family, isOurs := familyOf(members, known); isOurs {
		return family, nil
	}
	return runningOf(l, known), nil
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
	program, err := fs.ReadLink(l.table, path.Join(name, "exe"))
	if err != nil {
		return entries
	}
	found, err := l.statOf(name)
	if err != nil || found.hasEnded {
		return entries
	}
	return append(entries, Entry{ProcessID: found.identity(boot), StartedAt: found.startedAt(), Path: program})
}

func (l linux) boot() (string, error) {
	raw, err := fs.ReadFile(l.table, bootFile)
	if err != nil {
		return "", fmt.Errorf("proclist: which start of the machine this is: %w", err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (l linux) statOf(
	name string,
) (stat, error) {
	raw, err := fs.ReadFile(l.table, path.Join(name, "stat"))
	if err != nil {
		return stat{}, fmt.Errorf("%w: %s", ErrNotRunning, name)
	}

	fields := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:]))
	if len(fields) <= startField {
		return stat{}, fmt.Errorf("%w: %s", ErrNotRunning, name)
	}
	return newStat(name, fields)
}
