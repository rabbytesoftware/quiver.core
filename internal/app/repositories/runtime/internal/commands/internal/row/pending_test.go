package row_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type emitting interface {
	EmitEvent(
		current *domainRuntime.ArrowRuntime,
	) domainRuntime.ArrowRuntime
}

func TestPendingDepSync_IsCarriedThroughEveryCommand(
	t *testing.T,
) {
	const (
		added   = domain.Namespace("github.com/org/added@v1")
		kept    = domain.Namespace("github.com/org/kept@v1")
		left    = domain.Namespace("github.com/org/left@v1")
		removed = domain.Namespace("github.com/org/removed@v1")
	)
	ns := domain.Namespace("github.com/org/repo@v1")
	success := domainRuntime.ExecutionOutcomeSuccess
	pending := &domainRuntime.DepSyncInfo{
		AddedDeps:   []domain.Namespace{added},
		RemovedDeps: []domain.Namespace{removed},
		LeftDeps:    []domain.Namespace{left},
		KeptDeps:    []domain.Namespace{kept},
	}
	all := []domain.Namespace{added, kept, left, removed}
	tests := []struct {
		name    string
		method  string
		command emitting
		want    *domainRuntime.DepSyncInfo
	}{
		{
			name:    "advance a step",
			command: runtimecmds.AdvanceStep{Namespace: ns, ExecutionID: "exec-1", ToStatus: domainRuntime.StepStatusCompleted},
			want:    pending,
		},
		{name: "record a process", command: runtimecmds.RecordPID{Namespace: ns, ExecutionID: "exec-1", Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 4242, Birth: "1"}}}}, want: pending},
		{
			name:    "end a run",
			method:  domain.MethodExecute,
			command: runtimecmds.EndExecution{Namespace: ns, ExecutionID: "exec-1", Outcome: success},
			want:    pending,
		},
		{
			name:    "an update that failed",
			method:  domain.MethodUpdate,
			command: runtimecmds.EndExecution{Namespace: ns, ExecutionID: "exec-1", Outcome: domainRuntime.ExecutionOutcomeFailed},
			want:    pending,
		},
		{
			name:    "an update whose files are in place",
			method:  domain.MethodUpdate,
			command: runtimecmds.EndExecution{Namespace: ns, ExecutionID: "exec-1", Outcome: success},
			want:    &domainRuntime.DepSyncInfo{KeptDeps: all},
		},
		{name: "begin a run", command: runtimecmds.BeginExecution{Namespace: ns, Method: domain.MethodExecute}, want: pending},
		{name: "begin a stop", command: stop.Begin{Namespace: ns}, want: pending},
		{name: "begin an uninstall", command: runtimecmds.BeginUninstall{Namespace: ns}, want: pending},
		{name: "leave a run alone", command: runtimecmds.RecordDetached{Namespace: ns}, want: pending},
		{name: "recover after a crash", command: runtimecmds.RecoverInterrupted{Namespace: ns}, want: pending},
		{
			name:    "find another change",
			command: runtimecmds.MarkOutdated{Namespace: ns, RemovedDeps: []domain.Namespace{left}},
			want:    &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{left}, KeptDeps: []domain.Namespace{kept}},
		},
		{
			name:    "begin an update",
			command: runtimecmds.BeginUpdate{Namespace: ns},
			want: &domainRuntime.DepSyncInfo{
				RemovedDeps: []domain.Namespace{added, left, removed},
				KeptDeps:    []domain.Namespace{kept},
			},
		},
		{name: "begin an install", command: runtimecmds.BeginInstall{Namespace: ns}, want: &domainRuntime.DepSyncInfo{RemovedDeps: all}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.command.EmitEvent(&domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateInstalling,
				Execution: &domainRuntime.Execution{
					ID:     "exec-1",
					Method: tt.method,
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
			assert.Nil(t, runtimecmds.BeginInstall{Namespace: "github.com/org/repo@v1"}.EmitEvent(tt.current).PendingDepSync)
		})
	}
}
