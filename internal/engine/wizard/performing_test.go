package wizard

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestStop_BeforeTheNumberIsRecorded_EndsThatProgram(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := waitingRequest()
	run := w.Start(t.Context(), req)

	rec := runSync(t.Context(), w, stopRequest(req))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.NotEqual(t, domainRuntime.ExecutionOutcomeSuccess, collectEvents(run).Outcome)
}

func TestStop_RunHasMoreSteps_NoneOfThemBegins(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := waitingRequest()
	req.Steps = []domainstep.Step{
		domainstep.NewRunStep("wait", req.Steps[0].(domainstep.RunStep).Command.Resolve(""), false, "", false),
		domainstep.NewRunStep("never", "exit 0", false, "", true),
	}
	run := w.Start(t.Context(), req)
	first := awaitProgram(run, 1)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, stopRequest(req)).Outcome)

	for ev := range run.Events() {
		ev.Answer(nil)
		assert.NotEqual(t, EventKindStepStarted, ev.Kind)
		if ev.Kind != EventKindPID {
			continue
		}
		assert.Equal(t, first.FirstOne(), ev.Process.FirstOne(), "only another process of the same program is told")
	}
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, run.Outcome())
}

func TestStop_WizardWasShutDown_IsCancelled(
	t *testing.T,
) {
	w := newTestWizard(t)
	require.NoError(t, w.Shutdown(t.Context()))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, runSync(t.Context(), w, stopRequest(RunRequest{})).Outcome)
}

func TestStart_StepOfAMethodBesideTheArrow_SignalsItsProgram(
	t *testing.T,
) {
	w := newTestWizard(t)
	program := startWaiter(t, os.Args[0])
	req := newTestReq(domainstep.NewSignalStep("kill", domainstep.SignalKindKill, "", true))
	req.Method, req.Beside = "restart_hard", true
	req.Process = domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program.process}}

	require.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, req).Outcome)

	program.quit()
	assert.False(t, isRunning(w, program.process))
}
