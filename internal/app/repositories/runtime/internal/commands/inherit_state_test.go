package commands_test

import (
	"reflect"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const heir = domain.Namespace("github.com/user/repo@nightly")

func everyFieldSet() domainRuntime.ArrowRuntime {
	family := domainRuntime.Family{ProcessID: program(7), Group: 7, Own: []string{"/srv/app"}, Spared: []domainRuntime.ProcessID{program(8)}}
	return domainRuntime.ArrowRuntime{
		Ref:            testNs(),
		State:          domain.ArrowStateOutdated,
		LastReturn:     &domainRuntime.Return{ExecutionID: "run", JobID: "job-1"},
		LastJobReturn:  &domainRuntime.Return{ExecutionID: "run", JobID: "job-1"},
		PendingDepSync: &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{"github.com/user/java@v21"}, KeptDeps: []domain.Namespace{"github.com/user/redis@v7"}},
		LastSideReturn: &domainRuntime.Return{ExecutionID: "beside"},
		Execution:      &domainRuntime.Execution{Ports: []string{"GAME"}, Service: true, IsOver: true, Stops: &domainRuntime.Execution{ID: "stopped"}, Family: family},
		SideRun:        &domainRuntime.Execution{ID: "beside"},
		Process:        &domainRuntime.Process{Family: family},
		Unended:        domainRuntime.Processes{{Family: family}},
		NeedsLeft:      true,
	}
}

func TestInheritState_CarriesEveryFieldButTheUpdateOnes(
	t *testing.T,
) {
	left := everyFieldSet()
	fields := reflect.ValueOf(left)
	for i := range fields.NumField() {
		assert.False(t, fields.Field(i).IsZero(), "%s has no value in this test", fields.Type().Field(i).Name)
	}

	got := commands.InheritState{Namespace: heir, Left: left}.EmitEvent(nil)

	want := left
	want.Ref, want.State, want.PendingDepSync = heir, domain.ArrowStateReady, &domainRuntime.DepSyncInfo{KeptDeps: []domain.Namespace{"github.com/user/redis@v7"}}
	assert.Equal(t, want, got)
}

func TestInheritState_Validate(
	t *testing.T,
) {
	tests := []struct {
		name    string
		left    domainRuntime.ArrowRuntime
		current *domainRuntime.ArrowRuntime
		want    error
	}{
		{name: "ready", left: domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}},
		{name: "with an update ahead", left: domainRuntime.ArrowRuntime{State: domain.ArrowStateOutdated}},
		{
			name:    "the new name was here once",
			left:    domainRuntime.ArrowRuntime{State: domain.ArrowStateReady},
			current: &domainRuntime.ArrowRuntime{State: domain.ArrowStateAbsent},
		},
		{
			name:    "the new name is installed",
			left:    domainRuntime.ArrowRuntime{State: domain.ArrowStateReady},
			current: &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady},
			want:    asynxModels.ErrValidation,
		},
		{name: "it runs", left: domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning}, want: asynxModels.ErrValidation},
		{
			name: "a method runs beside it",
			left: domainRuntime.ArrowRuntime{State: domain.ArrowStateReady, SideRun: &domainRuntime.Execution{}},
			want: asynxModels.ErrValidation,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := commands.InheritState{Namespace: heir, Left: tt.left}.Validate(tt.current)

			assert.ErrorIs(t, err, tt.want)
		})
	}
}
