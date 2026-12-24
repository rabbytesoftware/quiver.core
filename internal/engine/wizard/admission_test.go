package wizard

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestWizard_Shutdown_CancelsActiveExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	exec := w.Start(context.Background(), newTestReq(newAwaiting(t).step))
	for ev := range exec.Events() {
		ev.Answer(nil)
		if ev.Kind == EventKindPID {
			go w.Shutdown(context.Background())
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotCancelExecuteMethodExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long.step},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)
	for ev := range exec.Events() {
		ev.Answer(nil)
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
			long.release(t)
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, exec.Outcome())
}

func TestWizard_Shutdown_CancelsAnExecutionThatHoldsASurface(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t).step.WithUI(domainstep.UIOptions{Static: "."})
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)

	for ev := range exec.Events() {
		ev.Answer(nil)
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotCancelCustomMethodExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    "start",
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long.step},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)
	for ev := range exec.Events() {
		ev.Answer(nil)
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
			long.release(t)
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotWaitForSurvivingExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long.step},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)

	for ev := range exec.Events() {
		ev.Answer(nil)
		if ev.Kind == EventKindPID {
			break
		}
	}

	require.NoError(t, w.Shutdown(context.Background()))

	long.release(t)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, collectEvents(exec).Outcome)
}

func TestWizard_Shutdown_CancelsARunBesideAnArrow(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := newTestReq(newAwaiting(t).step)
	req.Method = "backup"
	req.Beside = true
	run := w.Start(t.Context(), req)

	for ev := range run.Events() {
		ev.Answer(nil)
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, run.Outcome())
}

func TestWizard_Shutdown_Empty(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	err = w.Shutdown(context.Background())
	require.NoError(t, err)
}

func TestWizard_Shutdown_CancelledContext(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = w.Shutdown(ctx)
}

func TestProbe_AfterShutdown_Refused(
	t *testing.T,
) {
	w := newTestWizard(t)
	require.NoError(t, w.Shutdown(context.Background()))

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("detect", "exit 0", false, "5s", true),
	))

	require.ErrorIs(t, err, ErrShuttingDown)
}
