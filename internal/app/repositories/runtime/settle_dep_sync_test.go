package runtime_test

import (
	"context"
	"errors"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func newRepoWithDropped(
	t *testing.T,
	removed []domain.Namespace,
) runtime.Runtime {
	t.Helper()
	ax := newTestAsynxRuntime(t)
	seedState(t, ax, testNs(), domain.ArrowStateReady)
	repo := newRepoWithAssembler(t, ax, successAssembler())
	if len(removed) == 0 {
		return repo
	}
	require.NoError(t, repo.MarkOutdated(context.Background(), testNs(), nil, removed))
	return repo
}

func TestSettleDepSync(
	t *testing.T,
) {
	java := []domain.Namespace{"github.com/u/java@v17"}
	left := domainRuntime.DepSyncInfo{KeptDeps: java}
	tests := []struct {
		name    string
		removed []domain.Namespace
		pending domainRuntime.DepSyncInfo
		want    *domainRuntime.DepSyncInfo
	}{
		{name: "nothing was touched"},
		{name: "nothing was touched, and one stays", pending: left, want: &left},
		{name: "all are gone", removed: java},
		{name: "one stays", removed: java, pending: left, want: &left},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepoWithDropped(t, tt.removed)

			require.NoError(t, repo.SettleDepSync(context.Background(), testNs(), tt.pending))

			got, err := repo.GetRuntime(context.Background(), testNs())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.PendingDepSync)
		})
	}
}

func failingRuntime(
	readErr error,
	sendErr error,
) *appMocks.AsynxRuntime {
	return &appMocks.AsynxRuntime{
		GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
			return domainRuntime.ArrowRuntime{Ref: testNs(), PendingDepSync: &domainRuntime.DepSyncInfo{}}, readErr
		},
		SendWaitFn: func(
			context.Context,
			asynxModels.Command[domainRuntime.ArrowRuntime],
		) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
}

func TestSettleDepSync_Failures(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name    string
		readErr error
		sendErr error
		wantErr error
	}{
		{name: "the runtime can't be read", readErr: broken, wantErr: broken},
		{name: "another command was first", sendErr: asynxModels.ErrValidation, wantErr: apperrors.ErrStateViolation},
		{name: "the event can't be stored", sendErr: broken, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepoWithAssembler(t, failingRuntime(tt.readErr, tt.sendErr), successAssembler())

			err := repo.SettleDepSync(context.Background(), testNs(), domainRuntime.DepSyncInfo{})

			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
