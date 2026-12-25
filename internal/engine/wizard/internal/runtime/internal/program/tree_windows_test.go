//go:build windows

package program

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type nobodyRuns struct {
	family []domainRuntime.ProcessID
}

func (nobodyRuns) List(
	context.Context,
) ([]proclist.Entry, error) {
	return nil, nil
}

func (nobodyRuns) Identify(
	int,
) (domainRuntime.ProcessID, error) {
	return domainRuntime.ProcessID{}, nil
}

func (nobodyRuns) BeganAt(
	int,
) (time.Time, error) {
	return time.Time{}, proclist.ErrNotRunning
}

func (n nobodyRuns) TakenSince(
	pid int,
) (time.Time, error) {
	return n.BeganAt(pid)
}

func (nobodyRuns) IsRunning(
	domainRuntime.ProcessID,
) bool {
	return false
}

func (nobodyRuns) Describe(
	[]domainRuntime.ProcessID,
) []proclist.Entry {
	return nil
}

func (nobodyRuns) Successors(
	domainRuntime.Process,
) ([]domainRuntime.ProcessID, error) {
	return nil, nil
}

func (n nobodyRuns) Family(
	domainRuntime.Process,
	[]domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	return n.family, nil
}

func TestEnd_OnesThatAreGone_AreEachVisitedOnce(
	t *testing.T,
) {
	parent, child := domainRuntime.ProcessID{PID: 1 << 30, Birth: "1"}, domainRuntime.ProcessID{PID: 1<<30 + 4, Birth: "1"}
	list := nobodyRuns{family: []domainRuntime.ProcessID{parent, child}}
	var looked [][]domainRuntime.ProcessID
	look := func(
		known []domainRuntime.ProcessID,
	) {
		looked = append(looked, known)
	}
	tr := newTree(list, look, func() []domainRuntime.ProcessID { return list.family })
	defer tr.release()

	require.NoError(t, tr.end(t.Context(), []domainRuntime.ProcessID{parent}))

	assert.Len(t, tr.held, 2)
	require.Len(t, looked, 2)
	assert.Equal(t, []domainRuntime.ProcessID{parent}, looked[0])
	assert.ElementsMatch(t, []domainRuntime.ProcessID{parent, child}, looked[1])
}

type everybodyRuns struct {
	nobodyRuns
}

func (everybodyRuns) IsRunning(
	domainRuntime.ProcessID,
) bool {
	return true
}

func endsAndIsRefused(
	process windows.Handle,
	code uint32,
) error {
	if err := windows.TerminateProcess(process, code); err != nil {
		return err
	}
	return windows.ERROR_ACCESS_DENIED
}

func isRefused(
	windows.Handle,
	uint32,
) error {
	return windows.ERROR_ACCESS_DENIED
}

func TestEndOne_TheSystemRefuses_OnlyOneThatIsStillThereIsAFailure(
	t *testing.T,
) {
	for name, tc := range map[string]struct {
		terminate func(
			process windows.Handle,
			code uint32,
		) error
		patience time.Duration
		want     error
	}{
		"it was on its way out": {terminate: endsAndIsRefused, patience: time.Minute},
		"it goes on":            {terminate: isRefused, want: windows.ERROR_ACCESS_DENIED},
	} {
		t.Run(name, func(
			t *testing.T,
		) {
			cmd := exec.CommandContext(t.Context(), "ping", "-n", "300", "127.0.0.1")
			require.NoError(t, cmd.Start())
			defer func() { _, _ = cmd.Process.Kill(), cmd.Wait() }()
			tr := newTree(everybodyRuns{}, nil, nil)
			tr.terminate = tc.terminate
			defer tr.release()
			ctx, cancel := context.WithTimeout(t.Context(), tc.patience)
			defer cancel()

			err := tr.endOne(ctx, domainRuntime.ProcessID{PID: cmd.Process.Pid})

			require.ErrorIs(t, err, tc.want)
		})
	}
}
