//go:build darwin || linux

package wizard

import (
	"context"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func newWizard(
	t *testing.T,
) Wizard {
	t.Helper()
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)
	return w
}

func startProgram(
	t *testing.T,
	w Wizard,
	command string,
) (Execution, Event) {
	t.Helper()
	run := w.Start(context.Background(), RunRequest{
		Method:  domain.MethodExecute,
		Steps:   []domainstep.Step{domainstep.NewRunStep("run", command, false, "", true)},
		WorkDir: os.TempDir(),
	})
	for ev := range run.Events() {
		if ev.Kind != EventKindPID {
			continue
		}
		t.Cleanup(func() { _ = syscall.Kill(-ev.PID, syscall.SIGKILL) })
		return run, ev
	}
	require.FailNow(t, "the program was never reported")
	return nil, Event{}
}

func stopRequest(
	program Event,
	kind domainstep.SignalKind,
	timeout string,
) RunRequest {
	return RunRequest{
		Method:    domain.MethodStop,
		Steps:     []domainstep.Step{domainstep.NewSignalStep("stop", kind, timeout, true)},
		PID:       program.PID,
		StartedAt: program.StartedAt,
	}
}

func TestWizard_Stop_OfAStrangerWithThePID_SignalsNothing(
	t *testing.T,
) {
	w := newWizard(t)
	_, stranger := startProgram(t, w, "sleep 300")
	ours := stranger
	ours.StartedAt = "1/1"

	rec := collectEvents(w.Start(context.Background(), stopRequest(ours, domainstep.SignalKindKill, "")))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	assert.NoError(t, syscall.Kill(-stranger.PID, 0))
}
