package wizard

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func stopRequest(
	stops RunRequest,
) RunRequest {
	req := newTestReq(domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "", true))
	req.ID, req.Method, req.Stops = "the-stop", domain.MethodStop, stops.ID
	return req
}

func waitingRequest() RunRequest {
	command := "sleep 300"
	if goruntime.GOOS == "windows" {
		command = "ping -n 300 127.0.0.1"
	}
	req := newTestReq(domainstep.NewRunStep("wait", command, false, "", true))
	req.ID, req.Method = "the-run", domain.MethodExecute
	return req
}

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
	req.WorkDir = t.TempDir()
	req.Steps = []domainstep.Step{
		domainstep.NewRunStep("wait", req.Steps[0].(domainstep.RunStep).Command.Resolve(""), false, "", false),
		domainstep.NewRunStep("never", "echo begun > begun", false, "", true),
	}
	run := w.Start(t.Context(), req)
	for ev := range run.Events() {
		if ev.Kind == EventKindPID {
			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, stopRequest(req)).Outcome)
			break
		}
	}

	rest := collectEvents(run)

	assert.Empty(t, rest.Started)
	assert.NoFileExists(t, filepath.Join(req.WorkDir, "begun"))
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rest.Outcome)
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
	assert.False(t, w.IsSameProcess(program.process))
}
