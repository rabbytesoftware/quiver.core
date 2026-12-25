package commands_test

import (
	"testing"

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
	opened := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(7710), Own: []string{"/opt/app"}}}
	cmd := commands.AdoptProcess{Namespace: testNs(), ExecutionID: "adopted", Process: opened}

	for _, state := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated, domain.ArrowStateDetached} {
		row := busyRow(state, "")

		require.NoError(t, cmd.Validate(&row), state)
		got := cmd.EmitEvent(&row)

		want := row
		want.State = domain.ArrowStateRunning
		want.Execution = &domainRuntime.Execution{ID: "adopted", Method: domain.MethodExecute, Family: opened.Family}
		want.Process = &opened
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
	incomplete.PendingDepSync = &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{"github.com/user/java@v21"}}
	tests := map[string]struct {
		row     *domainRuntime.ArrowRuntime
		process domainRuntime.ProcessID
	}{
		"nothing there":        {nil, program(7710)},
		"already running":      {&busy, program(7710)},
		"not installed":        {&absent, program(7710)},
		"dependencies missing": {&incomplete, program(7710)},
		"no number":            {&ready, domainRuntime.ProcessID{Birth: "1"}},
		"no start time":        {&ready, domainRuntime.ProcessID{PID: 7710}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := commands.AdoptProcess{Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: tc.process}}}.Validate(tc.row)

			require.ErrorIs(t, err, asynxModels.ErrValidation)
		})
	}
}
