package row_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestWithRun_ChangesTheRunItNames(
	t *testing.T,
) {
	run := domainRuntime.Execution{ID: "run", WorkDir: "/new"}
	running := domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "run"}}
	stopping := domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "stop", Stops: running.Execution}}

	assert.Equal(t, run, *row.WithRun(&running, run).Execution)

	got := row.WithRun(&stopping, run).Execution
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

	got := row.WithoutProgram(&own, run)

	assert.Nil(t, got.Process)
	assert.Equal(t, domainRuntime.Execution{ID: "run"}, *got.Execution)
	assert.Equal(t, program, own.Execution.ProcessID)
	assert.Equal(t, other.Process, row.WithoutProgram(&other, run).Process)
	assert.Nil(t, row.WithoutProgram(&domainRuntime.ArrowRuntime{Execution: &run}, run).Process)
}
