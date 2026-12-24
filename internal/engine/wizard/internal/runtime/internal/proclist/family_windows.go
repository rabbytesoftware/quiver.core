//go:build windows

package proclist

import (
	"time"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type family struct {
	children map[int][]int
	seen     map[int]bool
	members  []domainRuntime.ProcessID
}

func newFamily(
	rows []windows.ProcessEntry32,
) *family {
	f := &family{children: make(map[int][]int, len(rows)), seen: make(map[int]bool)}
	for _, row := range rows {
		parent := int(row.ParentProcessID)
		f.children[parent] = append(f.children[parent], int(row.ProcessID))
	}
	return f
}

func (f *family) of(
	pid int,
) []domainRuntime.ProcessID {
	f.add(pid, time.Time{})
	return f.members
}

func (f *family) add(
	pid int,
	parentStarted time.Time,
) {
	if f.seen[pid] {
		return
	}
	f.seen[pid] = true

	process, err := open(pid)
	if err != nil {
		return
	}
	defer func() { _ = windows.CloseHandle(process) }()

	started, err := startOf(process)
	if err != nil || started.Before(parentStarted) {
		return
	}
	if !hasEnded(process) {
		f.members = append(f.members, identityOf(pid, started))
	}
	for _, child := range f.children[pid] {
		f.add(child, started)
	}
}
