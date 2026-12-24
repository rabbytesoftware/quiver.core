package commands_test

import (
	"testing"

	badgecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/badge"
	surfacecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/surface"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func program(
	pid int,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{PID: pid, Birth: "1"}
}

func started(
	pid int,
) domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(pid), Group: pid}}
}

func busyRow(
	state domain.ArrowState,
	method string,
) domainRuntime.ArrowRuntime {
	row := domainRuntime.ArrowRuntime{
		Ref:            testNs(),
		State:          state,
		LastReturn:     &domainRuntime.Return{ExecutionID: "before", Method: domain.MethodExecute},
		SideRun:        &domainRuntime.Execution{ID: "side", Method: "backup", Steps: shellSteps(), Family: domainRuntime.Family{ProcessID: program(50)}},
		LastSideReturn: &domainRuntime.Return{ExecutionID: "side-before", Method: "backup"},
		Process:        &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4821)}},
	}
	if method != "" {
		row.Execution = &domainRuntime.Execution{ID: "main", Method: method, Steps: shellSteps(), Family: domainRuntime.Family{ProcessID: program(4821)}}
	}
	return row
}

func shellSteps() []domainRuntime.StepProgress {
	return []domainRuntime.StepProgress{{Step: domainStep.NewRunStep("Go", "go", false, "", true), Status: domainRuntime.StepStatusPending}}
}

func TestEveryCommand_WithARunBeside_CarriesItAndTheProcessUntilItsRunIsOver(
	t *testing.T,
) {
	ns := testNs()
	held := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4821)}}
	tests := map[string]struct {
		row     domainRuntime.ArrowRuntime
		cmd     asynxModels.Command[domainRuntime.ArrowRuntime]
		process *domainRuntime.Process
	}{
		"advance_step":           {busyRow(domain.ArrowStateRunning, domain.MethodExecute), commands.AdvanceStep{Namespace: ns, ExecutionID: "main"}, held},
		"begin_execution":        {busyRow(domain.ArrowStateReady, ""), commands.BeginExecution{Namespace: ns, Method: domain.MethodExecute}, nil},
		"begin_install":          {busyRow(domain.ArrowStateAbsent, ""), commands.BeginInstall{Namespace: ns}, nil},
		"begin_stop":             {busyRow(domain.ArrowStateRunning, domain.MethodExecute), stop.Begin{Namespace: ns}, held},
		"begin_uninstall":        {busyRow(domain.ArrowStateReady, ""), commands.BeginUninstall{Namespace: ns}, nil},
		"begin_update":           {busyRow(domain.ArrowStateReady, ""), commands.BeginUpdate{Namespace: ns}, nil},
		"clear_surface":          {withSurface(busyRow(domain.ArrowStateRunning, domain.MethodExecute)), surfacecmds.Clear{Namespace: ns, ExecutionID: "main"}, held},
		"clear_version_outdated": {busyRow(domain.ArrowStateOutdated, ""), badgecmds.Clear{Namespace: ns}, held},
		"end_execution_of_stop":  {busyRow(domain.ArrowStateStopping, domain.MethodStop), commands.EndExecution{Namespace: ns, ExecutionID: "main"}, nil},
		"mark_outdated":          {busyRow(domain.ArrowStateReady, ""), commands.MarkOutdated{Namespace: ns}, held},
		"mark_version_outdated":  {busyRow(domain.ArrowStateReady, ""), badgecmds.Set{Namespace: ns}, held},
		"record_detached":        {busyRow(domain.ArrowStateRunning, domain.MethodExecute), commands.RecordDetached{Namespace: ns}, held},
		"record_pid_of_stop":     {busyRow(domain.ArrowStateStopping, domain.MethodStop), commands.RecordPID{Namespace: ns, ExecutionID: "main", Process: started(9)}, held},
		"record_preinstalled":    {busyRow(domain.ArrowStateAbsent, ""), commands.RecordPreinstalled{Namespace: ns}, held},
		"restart_execution":      {busyRow(domain.ArrowStateInstalling, domain.MethodInstall), commands.RestartExecution{Namespace: ns, ExecutionID: "main"}, held},
		"set_surface":            {busyRow(domain.ArrowStateRunning, domain.MethodExecute), surfacecmds.Set{Namespace: ns, ExecutionID: "main"}, held},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got := tc.cmd.EmitEvent(&tc.row)

			assert.Equal(t, tc.row.SideRun, got.SideRun)
			assert.Equal(t, tc.row.LastSideReturn, got.LastSideReturn)
			assert.Equal(t, tc.process, got.Process)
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
