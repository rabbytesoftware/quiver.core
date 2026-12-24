//go:build linux

package proclist

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	procFolder     = "/proc"
	ticksPerSecond = 100
	bootTimeSlack  = time.Second
	stateField     = 0
	startField     = 19
	bootTimeLine   = "\nbtime "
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
	folders, err := fs.ReadDir(l.table, ".")
	if err != nil {
		return nil, fmt.Errorf("proclist: list: %w", err)
	}
	boot, err := l.bootTime()
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(folders))
	for _, folder := range folders {
		entries = l.appendRunning(entries, folder.Name(), boot)
	}
	return entries, nil
}

func (l linux) StartedAt(
	pid int,
) (time.Time, error) {
	boot, err := l.bootTime()
	if err != nil {
		return time.Time{}, err
	}
	return l.startOf(strconv.Itoa(pid), boot)
}

func (l linux) Mark(
	pid int,
) (int64, error) {
	return l.ticksOf(strconv.Itoa(pid))
}

func (linux) SameStart(
	a time.Time,
	b time.Time,
) bool {
	return a.Sub(b).Abs() <= bootTimeSlack
}

func (l linux) appendRunning(
	entries []Entry,
	name string,
	boot time.Time,
) []Entry {
	pid, err := strconv.Atoi(name)
	if err != nil {
		return entries
	}
	program, err := fs.ReadLink(l.table, path.Join(name, "exe"))
	if err != nil {
		return entries
	}
	started, err := l.startOf(name, boot)
	if err != nil {
		return entries
	}
	return append(entries, Entry{PID: pid, StartedAt: started, Path: program})
}

func (l linux) startOf(
	name string,
	boot time.Time,
) (time.Time, error) {
	ticks, err := l.ticksOf(name)
	if err != nil {
		return time.Time{}, err
	}
	return boot.Add(time.Duration(ticks) * time.Second / ticksPerSecond), nil
}

func (l linux) ticksOf(
	name string,
) (int64, error) {
	raw, err := fs.ReadFile(l.table, path.Join(name, "stat"))
	if err != nil {
		return 0, fmt.Errorf("%w: %s", ErrNotRunning, name)
	}

	fields := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:]))
	if len(fields) <= startField || fields[stateField] == "Z" || fields[stateField] == "X" {
		return 0, fmt.Errorf("%w: %s", ErrNotRunning, name)
	}

	ticks, err := strconv.ParseInt(fields[startField], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("proclist: start of %s: %w", name, err)
	}
	return ticks, nil
}

func (l linux) bootTime() (time.Time, error) {
	raw, err := fs.ReadFile(l.table, "stat")
	if err != nil {
		return time.Time{}, fmt.Errorf("proclist: boot time: %w", err)
	}

	_, after, _ := strings.Cut("\n"+string(raw), bootTimeLine)
	line, _, _ := strings.Cut(after, "\n")
	seconds, err := strconv.ParseInt(strings.TrimSpace(line), 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("proclist: boot time: %w", err)
	}
	return time.Unix(seconds, 0).UTC(), nil
}
