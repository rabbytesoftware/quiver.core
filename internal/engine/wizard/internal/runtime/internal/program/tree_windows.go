//go:build windows

package program

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const (
	endedByQuiver  = 1
	goneWithinMsec = 5000
	endable        = windows.PROCESS_TERMINATE | windows.SYNCHRONIZE
)

type tree struct {
	list     proclist.Proclist
	familyOf func(
		known []domainRuntime.ProcessID,
	) []domainRuntime.ProcessID
	held map[domainRuntime.ProcessID]windows.Handle
}

func newTree(
	list proclist.Proclist,
	familyOf func(
		known []domainRuntime.ProcessID,
	) []domainRuntime.ProcessID,
) *tree {
	return &tree{list: list, familyOf: familyOf, held: make(map[domainRuntime.ProcessID]windows.Handle)}
}

func (t *tree) end(
	processes []domainRuntime.ProcessID,
) error {
	var failed []error
	for len(processes) > 0 {
		failed = append(failed, t.endEach(processes))
		processes = t.startedMeanwhile()
	}
	return errors.Join(failed...)
}

func (t *tree) endEach(
	processes []domainRuntime.ProcessID,
) error {
	var failed []error
	for _, process := range processes {
		failed = append(failed, t.endOne(process))
	}
	return errors.Join(failed...)
}

func (t *tree) endOne(
	process domainRuntime.ProcessID,
) error {
	held, err := windows.OpenProcess(endable, false, uint32(process.PID))
	t.held[process] = held
	if !t.list.IsRunning(process) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("program: open %d: %w", process.PID, err)
	}

	if err := windows.TerminateProcess(held, endedByQuiver); err != nil && t.list.IsRunning(process) {
		return fmt.Errorf("program: end %d: %w", process.PID, err)
	}
	if _, err := windows.WaitForSingleObject(held, goneWithinMsec); err != nil {
		return fmt.Errorf("program: wait for %d: %w", process.PID, err)
	}
	return nil
}

func (t *tree) startedMeanwhile() []domainRuntime.ProcessID {
	family := t.familyOf(slices.Collect(maps.Keys(t.held)))
	return slices.DeleteFunc(slices.Clone(family), func(
		process domainRuntime.ProcessID,
	) bool {
		_, isHeld := t.held[process]
		return isHeld
	})
}

func (t *tree) release() {
	for _, process := range t.held {
		_ = windows.CloseHandle(process)
	}
}
