package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
