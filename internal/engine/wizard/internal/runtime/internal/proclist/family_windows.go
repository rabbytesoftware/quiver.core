//go:build windows

package proclist

import (
	"time"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
)

type belongs func(
	process windows.Handle,
	started time.Time,
) bool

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

func (f *family) add(
	pid int,
	isOurs belongs,
) {
	if f.seen[pid] {
		return
	}
	process, err := open(pid)
	if err != nil {
		return
	}
	defer func() { _ = windows.CloseHandle(process) }()

	started, err := startOf(process)
	if err != nil || !isOurs(process, started) {
		return
	}
	f.seen[pid] = true
	if !hasEnded(process) {
		f.members = append(f.members, identityOf(pid, started))
	}
	for _, child := range f.children[pid] {
		f.add(child, startedSince(started))
	}
}

func (f *family) addJobOf(
	process domainRuntime.ProcessID,
) error {
	held, err := job.Open(process)
	if err != nil {
		return err
	}
	defer held.Close()

	pids, err := held.Members()
	if err != nil {
		return err
	}
	isMember := func(process windows.Handle, _ time.Time) bool { return held.Has(process) }
	for _, pid := range pids {
		f.add(pid, isMember)
	}
	return nil
}

func isProcess(
	process domainRuntime.ProcessID,
) belongs {
	return func(
		_ windows.Handle,
		started time.Time,
	) bool {
		return identityOf(process.PID, started) == process
	}
}

func startedSince(
	parent time.Time,
) belongs {
	return func(
		_ windows.Handle,
		started time.Time,
	) bool {
		return !started.Before(parent)
	}
}
