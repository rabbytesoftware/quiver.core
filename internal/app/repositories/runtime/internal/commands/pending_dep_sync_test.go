package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type emitting interface {
	EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime
}

func TestPendingDepSync_IsCarriedThroughEveryCommand(
	t *testing.T,
) {
	const (
		added   = domain.Namespace("github.com/org/added@v1")
		removed = domain.Namespace("github.com/org/removed@v1")
	)
	ns := testNs()
	pending := &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{added}, RemovedDeps: []domain.Namespace{removed}}
	touched := &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{added, removed}}
	tests := []struct {
		name    string
		command emitting
		want    *domainRuntime.DepSyncInfo
	}{
		{
			name: "advance a step",
			command: runtimecmds.AdvanceStep{
				Namespace:   ns,
				ExecutionID: "exec-1",
				ToStatus:    domainRuntime.StepStatusCompleted,
			},
			want: pending,
		},
		{name: "record a process", command: runtimecmds.RecordPID{Namespace: ns, ExecutionID: "exec-1", PID: 4242}, want: pending},
		{
			name: "end a run",
			command: runtimecmds.EndExecution{
				Namespace:   ns,
				ExecutionID: "exec-1",
				Outcome:     domainRuntime.ExecutionOutcomeSuccess,
			},
			want: pending,
		},
		{name: "begin a run", command: runtimecmds.BeginExecution{Namespace: ns, Method: domain.MethodExecute}, want: pending},
		{name: "begin a stop", command: runtimecmds.BeginStop{Namespace: ns}, want: pending},
		{name: "begin an uninstall", command: runtimecmds.BeginUninstall{Namespace: ns}, want: pending},
		{name: "leave a run alone", command: runtimecmds.RecordDetached{Namespace: ns}, want: pending},
		{name: "recover after a crash", command: runtimecmds.RecoverInterrupted{Namespace: ns}, want: pending},
		{name: "begin an update", command: runtimecmds.BeginUpdate{Namespace: ns}, want: touched},
		{name: "begin an install", command: runtimecmds.BeginInstall{Namespace: ns}, want: touched},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.command.EmitEvent(&domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateInstalling,
				Execution: &domainRuntime.Execution{
					ID:     "exec-1",
					Method: domain.MethodInstall,
					Steps:  []domainRuntime.StepProgress{{Status: domainRuntime.StepStatusRunning}},
				},
				PendingDepSync: pending,
			})

			assert.Equal(t, tt.want, got.PendingDepSync)
		})
	}
}

func TestPendingDepSync_NothingTouched_LeavesNothing(
	t *testing.T,
) {
	tests := []struct {
		name    string
		current *domainRuntime.ArrowRuntime
	}{
		{name: "no runtime"},
		{name: "nothing changed", current: &domainRuntime.ArrowRuntime{}},
		{name: "nothing listed", current: &domainRuntime.ArrowRuntime{PendingDepSync: &domainRuntime.DepSyncInfo{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Nil(t, runtimecmds.BeginInstall{Namespace: testNs()}.EmitEvent(tt.current).PendingDepSync)
		})
	}
}
