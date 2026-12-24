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
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

var opened = time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC)

func busyRow(
	state domain.ArrowState,
	method string,
) domainRuntime.ArrowRuntime {
	row := domainRuntime.ArrowRuntime{
		Ref:            testNs(),
		State:          state,
		LastReturn:     &domainRuntime.Return{ExecutionID: "before", Method: domain.MethodExecute},
		SideRun:        &domainRuntime.Execution{ID: "side", Method: "backup", Steps: shellSteps(), PID: 50, StartedAt: opened},
		LastSideReturn: &domainRuntime.Return{ExecutionID: "side-before", Method: "backup"},
		Process:        &domainRuntime.Process{PID: 4821, StartedAt: opened},
	}
	if method != "" {
		row.Execution = &domainRuntime.Execution{ID: "main", Method: method, Steps: shellSteps(), PID: 4821, StartedAt: opened}
	}
	return row
}

func shellSteps() []domainRuntime.StepProgress {
	return []domainRuntime.StepProgress{{Step: domainStep.NewRunStep("Go", "go", false, "", true), Status: domainRuntime.StepStatusPending}}
}

func TestEveryCommand_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	ns := testNs()
	tests := map[string]struct {
		row domainRuntime.ArrowRuntime
		cmd asynxModels.Command[domainRuntime.ArrowRuntime]
	}{
		"advance_step":           {busyRow(domain.ArrowStateRunning, domain.MethodExecute), commands.AdvanceStep{Namespace: ns, ExecutionID: "main"}},
		"begin_execution":        {busyRow(domain.ArrowStateReady, ""), commands.BeginExecution{Namespace: ns, Method: domain.MethodExecute}},
		"begin_install":          {busyRow(domain.ArrowStateAbsent, ""), commands.BeginInstall{Namespace: ns}},
		"begin_stop":             {busyRow(domain.ArrowStateRunning, domain.MethodExecute), commands.BeginStop{Namespace: ns}},
		"begin_uninstall":        {busyRow(domain.ArrowStateReady, ""), commands.BeginUninstall{Namespace: ns}},
		"begin_update":           {busyRow(domain.ArrowStateReady, ""), commands.BeginUpdate{Namespace: ns}},
		"clear_surface":          {withSurface(busyRow(domain.ArrowStateRunning, domain.MethodExecute)), commands.ClearSurface{Namespace: ns, ExecutionID: "main"}},
		"clear_version_outdated": {busyRow(domain.ArrowStateOutdated, ""), commands.ClearVersionOutdated{Namespace: ns}},
		"end_execution_of_stop":  {busyRow(domain.ArrowStateStopping, domain.MethodStop), commands.EndExecution{Namespace: ns, ExecutionID: "main"}},
		"mark_outdated":          {busyRow(domain.ArrowStateReady, ""), commands.MarkOutdated{Namespace: ns}},
		"mark_version_outdated":  {busyRow(domain.ArrowStateReady, ""), commands.MarkVersionOutdated{Namespace: ns}},
		"record_detached":        {busyRow(domain.ArrowStateRunning, domain.MethodExecute), commands.RecordDetached{Namespace: ns}},
		"record_pid_of_stop":     {busyRow(domain.ArrowStateStopping, domain.MethodStop), commands.RecordPID{Namespace: ns, ExecutionID: "main", PID: 9}},
		"record_preinstalled":    {busyRow(domain.ArrowStateAbsent, ""), commands.RecordPreinstalled{Namespace: ns}},
		"restart_execution":      {busyRow(domain.ArrowStateInstalling, domain.MethodInstall), commands.RestartExecution{Namespace: ns, ExecutionID: "main"}},
		"set_surface":            {busyRow(domain.ArrowStateRunning, domain.MethodExecute), commands.SetSurface{Namespace: ns, ExecutionID: "main"}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got := tc.cmd.EmitEvent(&tc.row)

			assert.Equal(t, tc.row.SideRun, got.SideRun)
			assert.Equal(t, tc.row.LastSideReturn, got.LastSideReturn)
			assert.Equal(t, tc.row.Process, got.Process)
			assert.Equal(t, ns, got.Ref)
		})
	}
}

func withSurface(
	row domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	row.Execution.Surface = &domainRuntime.Surface{Mode: "bridge"}
	return row
}

func TestProcess_ItsRunEndedOrIsLost_IsForgotten(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	ended := commands.EndExecution{ExecutionID: "main", Outcome: domainRuntime.ExecutionOutcomeUnknown}.EmitEvent(&row)
	lost := commands.RecoverInterrupted{Namespace: testNs()}.EmitEvent(&row)

	assert.Nil(t, ended.Process)
	assert.Equal(t, row.SideRun, ended.SideRun)
	assert.Equal(t, domain.ArrowStateReady, ended.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, ended.LastReturn.Outcome)
	assert.Nil(t, lost.Process)
	assert.Equal(t, row.SideRun, lost.SideRun)
}

func TestRecordPID_WhileRunning_RemembersTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	got := commands.RecordPID{ExecutionID: "main", PID: 77, StartedAt: opened.Add(time.Hour)}.EmitEvent(&row)

	assert.Equal(t, &domainRuntime.Process{PID: 77, StartedAt: opened.Add(time.Hour)}, got.Process)
	assert.Equal(t, 77, got.Execution.PID)
	assert.Equal(t, opened.Add(time.Hour), got.Execution.StartedAt)
	assert.Equal(t, 4821, row.Execution.PID)
}

func TestBeginStop_WithoutSteps_AsksTheProcessTheRowKnowsByThen(
	t *testing.T,
) {
	quit := domainStep.NewSignalStep("Quit", domainStep.SignalKindGraceful, "", true)
	saves := domainStep.NewRunStep("Save", "save.sh", false, "", true)
	known := domainRuntime.ArrowRuntime{Process: &domainRuntime.Process{PID: 4821}}
	tests := map[string]struct {
		row  domainRuntime.ArrowRuntime
		cmd  commands.BeginStop
		want []domainRuntime.StepProgress
	}{
		"a known process": {known, commands.BeginStop{}, []domainRuntime.StepProgress{{Step: quit, Status: domainRuntime.StepStatusPending}}},
		"steps of its own": {known, commands.BeginStop{Steps: []domainStep.Step{saves}}, []domainRuntime.StepProgress{
			{Step: saves, Status: domainRuntime.StepStatusPending},
		}},
		"no known process": {domainRuntime.ArrowRuntime{}, commands.BeginStop{}, []domainRuntime.StepProgress{}},
	}
	for name, tt := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tt.want, tt.cmd.EmitEvent(&tt.row).Execution.Steps)
		})
	}
}

func TestBeginStop_TakesTheNumberOfTheProcess(
	t *testing.T,
) {
	known := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	known.Execution.PID = 1
	older := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	older.Process = nil
	detached := busyRow(domain.ArrowStateDetached, "")
	detached.Process = nil

	assert.Equal(t, 4821, commands.BeginStop{}.EmitEvent(&known).Execution.PID)
	assert.Equal(t, 4821, commands.BeginStop{}.EmitEvent(&older).Execution.PID)
	assert.Zero(t, commands.BeginStop{}.EmitEvent(&detached).Execution.PID)
	assert.Zero(t, commands.BeginStop{}.EmitEvent(nil).Execution.PID)
}

func TestAdvanceStep_OnlyAFailedRunStep_KeepsItsLastLines(
	t *testing.T,
) {
	fetch := []domainRuntime.StepProgress{{Step: domainStep.NewFetchStep("Get", "https://example.com/a", "a", "", "", true)}}
	tests := map[string]struct {
		steps  []domainRuntime.StepProgress
		status domainRuntime.StepStatus
		want   string
	}{
		"failed run step":    {shellSteps(), domainRuntime.StepStatusFailed, "no such file\n"},
		"succeeded run step": {shellSteps(), domainRuntime.StepStatusCompleted, ""},
		"failed fetch step":  {fetch, domainRuntime.StepStatusFailed, ""},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
			row.Execution.Steps = tc.steps

			got := commands.AdvanceStep{ExecutionID: "main", ToStatus: tc.status, Output: "no such file\n"}.EmitEvent(&row)

			require.Len(t, got.Execution.Steps, 1)
			assert.Equal(t, tc.want, got.Execution.Steps[0].Output)
			assert.Equal(t, tc.status, got.Execution.Steps[0].Status)
			assert.Empty(t, tc.steps[0].Output)
		})
	}
}
