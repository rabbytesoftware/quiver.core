package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func restingRow(
	state domain.ArrowState,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{Ref: testNs(), State: state}
}

func workingRow(
	state domain.ArrowState,
	method string,
) domainRuntime.ArrowRuntime {
	row := busyRow(state, method)
	row.SideRun = nil
	return row
}

func accepted(
	row domainRuntime.ArrowRuntime,
	methods map[string]asynxModels.Command[domainRuntime.ArrowRuntime],
) []string {
	var got []string
	for name, method := range methods {
		if method.Validate(&row) == nil {
			got = append(got, name)
		}
	}
	return got
}

func TestEveryMethod_InEveryState(
	t *testing.T,
) {
	running := []domain.ArrowState{domain.ArrowStateRunning}
	methods := map[string]asynxModels.Command[domainRuntime.ArrowRuntime]{
		"install":           commands.BeginInstall{},
		"update":            commands.BeginUpdate{},
		"uninstall":         commands.BeginUninstall{},
		"execute":           commands.BeginExecution{Method: domain.MethodExecute},
		"stop":              stop.Begin{},
		"custom":            commands.BeginExecution{Method: "check"},
		"custom, running":   commands.BeginExecution{Method: "backup", AvailableIn: running},
		"beside, running":   side.Begin{Method: "backup"},
		"opened outside it": commands.AdoptProcess{Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(7710)}}},
	}
	atRest := []string{"update", "uninstall", "execute", "custom", "opened outside it"}
	tests := map[string]struct {
		row  domainRuntime.ArrowRuntime
		want []string
	}{
		"absent":       {restingRow(domain.ArrowStateAbsent), []string{"install"}},
		"removed":      {restingRow(domain.ArrowStateRemoved), []string{"install"}},
		"ready":        {restingRow(domain.ArrowStateReady), atRest},
		"outdated":     {restingRow(domain.ArrowStateOutdated), atRest},
		"detached":     {restingRow(domain.ArrowStateDetached), []string{"stop", "opened outside it"}},
		"running":      {workingRow(domain.ArrowStateRunning, domain.MethodExecute), []string{"stop", "beside, running"}},
		"stopping":     {workingRow(domain.ArrowStateStopping, domain.MethodStop), nil},
		"draining":     {workingRow(domain.ArrowStateDraining, domain.MethodStop), nil},
		"installing":   {workingRow(domain.ArrowStateInstalling, domain.MethodInstall), nil},
		"updating":     {workingRow(domain.ArrowStateUpdating, domain.MethodUpdate), nil},
		"uninstalling": {workingRow(domain.ArrowStateUninstalling, domain.MethodUninstall), nil},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.ElementsMatch(t, tc.want, accepted(tc.row, methods))
		})
	}
}

func TestBeginExecution_WithARunBeside_CarriesItAndForgetsTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")

	assertCarriesTheRunBeside(t, row, commands.BeginExecution{Namespace: testNs(), Method: domain.MethodExecute}, nil)
}

func TestBeginExecution_WithARunBeside_RefusesOnlyACustomMethod(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")

	assertRefusedAsMethodRunning(t, commands.BeginExecution{Method: "backup"})
	assert.NoError(t, commands.BeginExecution{Method: domain.MethodExecute}.Validate(&row))
}
