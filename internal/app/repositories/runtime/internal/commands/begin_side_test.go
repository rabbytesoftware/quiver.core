package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestBeginSide_RunningArrow_StandsBesideIt(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	row.SideRun = nil
	step := domainStep.NewRunStep("Back up", "backup.sh", false, "", true)
	cmd := commands.BeginSide{
		Namespace:   testNs(),
		ExecutionID: "side",
		Method:      "backup",
		Steps:       []domainStep.Step{step},
		Variables:   map[string]string{"A": "b"},
		WorkDir:     "/work",
	}

	require.NoError(t, cmd.Validate(&row))
	got := cmd.EmitEvent(&row)

	want := row
	want.SideRun = &domainRuntime.Execution{
		ID:        "side",
		Method:    "backup",
		Steps:     []domainRuntime.StepProgress{{Step: step, Status: domainRuntime.StepStatusPending}},
		Variables: map[string]string{"A": "b"},
		WorkDir:   "/work",
	}
	assert.Equal(t, want, got)
	assert.Equal(t, "runtime.side_begun."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}

func TestBeginSide_Refused(
	t *testing.T,
) {
	free := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	free.SideRun = nil
	ready := busyRow(domain.ArrowStateReady, "")
	ready.SideRun = nil
	taken := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	window := domainStep.NewRunStep("Show", "show", false, "", true).WithUI(domainStep.UIOptions{})
	tests := map[string]struct {
		row    *domainRuntime.ArrowRuntime
		steps  []domainStep.Step
		method bool
	}{
		"nothing there":          {row: nil},
		"arrow isn't running":    {row: &ready},
		"it opens an interface":  {row: &free, steps: []domainStep.Step{window}},
		"another runs beside it": {row: &taken, method: true},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			err := commands.BeginSide{Method: "check", Steps: tc.steps}.Validate(tc.row)

			require.ErrorIs(t, err, asynxModels.ErrValidation)
			assert.Equal(t, tc.method, isMethodRunning(err, "backup"))
		})
	}
}

func TestLifecycle_WithARunBeside_IsRefusedAsMethodRunning(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")
	refused := map[string]asynxModels.Command[domainRuntime.ArrowRuntime]{
		"update":        commands.BeginUpdate{},
		"uninstall":     commands.BeginUninstall{},
		"custom method": commands.BeginExecution{Method: "backup"},
	}

	for name, cmd := range refused {
		t.Run(name, func(
			t *testing.T,
		) {
			err := cmd.Validate(&row)

			require.ErrorIs(t, err, asynxModels.ErrValidation)
			assert.True(t, isMethodRunning(err, "backup"))
		})
	}
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	assert.NoError(t, commands.BeginStop{}.Validate(&running))
	assert.NoError(t, commands.BeginExecution{Method: domain.MethodExecute}.Validate(&row))
}

func isMethodRunning(
	err error,
	method string,
) bool {
	code, _, detail := apperrors.Describe(err)
	return code == "method_running" && detail["method"] == method
}
