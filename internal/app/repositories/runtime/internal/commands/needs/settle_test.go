package needs_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/needs"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const app = domain.Namespace("github.com/user/repo@v1.0.0")

func TestSettle_Validate(
	t *testing.T,
) {
	tests := []struct {
		name    string
		current *domainRuntime.ArrowRuntime
		want    error
	}{
		{name: "no runtime", want: asynxModels.ErrValidation},
		{name: "a runtime that was never written", current: &domainRuntime.ArrowRuntime{}, want: asynxModels.ErrValidation},
		{name: "something to settle", current: &domainRuntime.ArrowRuntime{Ref: app}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(
			t *testing.T,
		) {
			err := needs.Settle{Namespace: app}.Validate(tt.current)

			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestSettle_EmitEvent(
	t *testing.T,
) {
	left := domainRuntime.DepSyncInfo{LeftDeps: []domain.Namespace{"github.com/u/java@v17"}}
	tests := []struct {
		name    string
		pending domainRuntime.DepSyncInfo
		want    *domainRuntime.DepSyncInfo
	}{
		{name: "all are gone"},
		{name: "one stays", pending: left, want: &left},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(
			t *testing.T,
		) {
			settle := needs.Settle{Namespace: app, Pending: tt.pending}
			current := domainRuntime.ArrowRuntime{
				Ref:            app,
				State:          domain.ArrowStateReady,
				LastReturn:     &domainRuntime.Return{Method: domain.MethodUpdate},
				PendingDepSync: &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{"github.com/u/redis@v1"}},
			}
			want := current
			want.PendingDepSync = tt.want

			assert.Equal(t, want, settle.EmitEvent(&current))
			assert.Equal(t, app.String(), settle.AggregateID())
			assert.Equal(t, "runtime.deps_settled."+app.String(), settle.EventName())
			assert.True(t, settle.ShouldSnapshot())
		})
	}
}
