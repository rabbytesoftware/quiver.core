package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestWithRun_ChangesTheRunItNames(
	t *testing.T,
) {
	run := domainRuntime.Execution{ID: "run", WorkDir: "/new"}
	running := domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "run"}}
	stopping := domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "stop", Stops: running.Execution}}

	assert.Equal(t, run, *withRun(&running, run).Execution)

	got := withRun(&stopping, run).Execution
	assert.Equal(t, "stop", got.ID)
	assert.Equal(t, run, *got.Stops)
	assert.Empty(t, running.Execution.WorkDir)
}

func TestWithoutProgram_ForgetsOnlyWhatItsRunStarted(
	t *testing.T,
) {
	program := domainRuntime.ProcessID{PID: 4, Birth: "1"}
	run := domainRuntime.Execution{ID: "run", Family: domainRuntime.Family{ProcessID: program, Group: 4}}
	own := domainRuntime.ArrowRuntime{Execution: &run, Process: &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program}}}
	other := domainRuntime.ArrowRuntime{Execution: &run, Process: &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 5}}}}

	got := withoutProgram(&own, run)

	assert.Nil(t, got.Process)
	assert.Equal(t, domainRuntime.Execution{ID: "run"}, *got.Execution)
	assert.Equal(t, program, own.Execution.ProcessID)
	assert.Equal(t, other.Process, withoutProgram(&other, run).Process)
	assert.Nil(t, withoutProgram(&domainRuntime.ArrowRuntime{Execution: &run}, run).Process)
}

func TestReturn_SaysHowTheRunEnded(
	t *testing.T,
) {
	run := domainRuntime.Execution{
		ID:        "main",
		Method:    "backup",
		Steps:     initialSteps([]domainStep.Step{runs}),
		Variables: map[string]string{"A": "b"},
	}

	assert.Equal(t, &domainRuntime.Return{
		ExecutionID: "main",
		Method:      "backup",
		Outcome:     domainRuntime.ExecutionOutcomeFailed,
		Steps:       run.Steps,
		Variables:   run.Variables,
	}, returnOf(run, domainRuntime.ExecutionOutcomeFailed))
}
