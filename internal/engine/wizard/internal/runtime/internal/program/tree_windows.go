//go:build windows

package program

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const (
	endedByQuiver = 1
	goneWithin    = 5 * time.Second
	endable       = windows.PROCESS_TERMINATE | windows.SYNCHRONIZE
)

type tree struct {
	list     proclist.Proclist
	lookFrom func(
		known []domainRuntime.ProcessID,
	)
	family func() []domainRuntime.ProcessID
	held   map[domainRuntime.ProcessID]windows.Handle

	terminate func(
		process windows.Handle,
		code uint32,
	) error
}

func newTree(
	list proclist.Proclist,
	lookFrom func(
		known []domainRuntime.ProcessID,
	),
	family func() []domainRuntime.ProcessID,
) *tree {
	return &tree{
		list: list, lookFrom: lookFrom, family: family, held: make(map[domainRuntime.ProcessID]windows.Handle),
		terminate: windows.TerminateProcess,
	}
}

func (t *tree) end(
	ctx context.Context,
	processes []domainRuntime.ProcessID,
) error {
	var failed []error
	for len(processes) > 0 {
		if len(t.held) > 0 && ctx.Err() != nil {
			return errors.Join(append(failed, errOutOfTime(ctx))...)
		}
		failed = append(failed, t.endEach(ctx, processes))
		t.lookFrom(slices.Collect(maps.Keys(t.held)))
		processes = t.notHeld()
	}
	return errors.Join(failed...)
}

func (t *tree) endEach(
	ctx context.Context,
	processes []domainRuntime.ProcessID,
) error {
	var failed []error
	for _, process := range processes {
		failed = append(failed, t.endOne(ctx, process))
	}
	return errors.Join(failed...)
}

func (t *tree) endOne(
	ctx context.Context,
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

	refusal := t.terminate(held, endedByQuiver)
	told, err := windows.WaitForSingleObject(held, uint32(patienceIn(ctx).Milliseconds()))
	if err != nil {
		return fmt.Errorf("program: wait for %d: %w", process.PID, err)
	}
	if refusal != nil && told != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("program: end %d: %w", process.PID, refusal)
	}
	return nil
}

func patienceIn(
	ctx context.Context,
) time.Duration {
	deadline, isBound := ctx.Deadline()
	if !isBound {
		return goneWithin
	}
	return min(max(time.Until(deadline), 0), goneWithin)
}

func (t *tree) notHeld() []domainRuntime.ProcessID {
	return slices.DeleteFunc(slices.Clone(t.family()), func(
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
