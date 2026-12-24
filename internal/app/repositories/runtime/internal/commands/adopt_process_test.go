package commands_test

import (
	"testing"
	"time"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestAdoptProcess_RestingArrow_RunsWithIt(
	t *testing.T,
) {
	cmd := commands.AdoptProcess{Namespace: testNs(), ExecutionID: "adopted", PID: 7710, StartedAt: opened}

	for _, state := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated, domain.ArrowStateDetached} {
		row := busyRow(state, "")

		require.NoError(t, cmd.Validate(&row), state)
		got := cmd.EmitEvent(&row)

		want := row
		want.State = domain.ArrowStateRunning
		want.Execution = &domainRuntime.Execution{ID: "adopted", Method: domain.MethodExecute, PID: 7710, StartedAt: opened}
		want.Process = &domainRuntime.Process{PID: 7710, StartedAt: opened}
		assert.Equal(t, want, got, state)
	}
	assert.Equal(t, "runtime.begun."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}

func TestAdoptProcess_Refused(
	t *testing.T,
) {
	ready := busyRow(domain.ArrowStateReady, "")
	busy := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	absent := busyRow(domain.ArrowStateAbsent, "")
	incomplete := busyRow(domain.ArrowStateOutdated, "")
	incomplete.PendingDepSync = &domainRuntime.DepSyncInfo{}
	tests := map[string]struct {
		row     *domainRuntime.ArrowRuntime
		pid     int
		started time.Time
	}{
		"nothing there":        {nil, 7710, opened},
		"already running":      {&busy, 7710, opened},
		"not installed":        {&absent, 7710, opened},
		"dependencies missing": {&incomplete, 7710, opened},
		"no number":            {&ready, 0, opened},
		"no start time":        {&ready, 7710, time.Time{}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := commands.AdoptProcess{PID: tc.pid, StartedAt: tc.started}.Validate(tc.row)

			require.ErrorIs(t, err, asynxModels.ErrValidation)
		})
	}
}
