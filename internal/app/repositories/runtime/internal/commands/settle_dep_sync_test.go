package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestSettleDepSync_Validate(
	t *testing.T,
) {
	tests := []struct {
		name    string
		current *domainRuntime.ArrowRuntime
		wantErr bool
	}{
		{name: "no runtime", wantErr: true},
		{name: "nothing to settle", current: &domainRuntime.ArrowRuntime{}, wantErr: true},
		{name: "something to settle", current: &domainRuntime.ArrowRuntime{PendingDepSync: &domainRuntime.DepSyncInfo{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := runtimecmds.SettleDepSync{Namespace: testNs()}.Validate(tt.current)

			assert.Equal(t, tt.wantErr, isValidationErr(err), "error: %v", err)
		})
	}
}

func TestSettleDepSync_EmitEvent(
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
		t.Run(tt.name, func(t *testing.T) {
			settle := runtimecmds.SettleDepSync{Namespace: testNs(), Pending: tt.pending}
			current := domainRuntime.ArrowRuntime{
				Ref:            testNs(),
				State:          domain.ArrowStateReady,
				LastReturn:     &domainRuntime.Return{Method: domain.MethodUpdate},
				PendingDepSync: &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{"github.com/u/redis@v1"}},
			}
			want := current
			want.PendingDepSync = tt.want

			assert.Equal(t, want, settle.EmitEvent(&current))
			assert.Equal(t, testNs().String(), settle.AggregateID())
			assert.Equal(t, "runtime.deps_settled."+testNs().String(), settle.EventName())
			assert.True(t, settle.ShouldSnapshot())
		})
	}
}
