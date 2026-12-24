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
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestSettleDepSync(
	t *testing.T,
) {
	java := []domain.Namespace{"github.com/u/java@v17"}
	tests := []struct {
		name    string
		removed []domain.Namespace
		left    []domain.Namespace
		want    *domainRuntime.DepSyncInfo
	}{
		{name: "nothing was touched"},
		{name: "all are gone", removed: java},
		{name: "one stays", removed: java, left: java, want: &domainRuntime.DepSyncInfo{RemovedDeps: java}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			ax := newTestAsynxRuntime(t)
			seedState(t, ax, testNs(), domain.ArrowStateReady)
			repo := newRepoWithAssembler(t, ax, successAssembler())
			if tt.removed != nil {
				require.NoError(t, repo.MarkOutdated(ctx, testNs(), nil, tt.removed))
			}

			require.NoError(t, repo.SettleDepSync(ctx, testNs(), tt.left))

			got, err := repo.GetRuntime(ctx, testNs())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.PendingDepSync)
		})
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
			ax := &appMocks.AsynxRuntime{
				GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
					return domainRuntime.ArrowRuntime{PendingDepSync: &domainRuntime.DepSyncInfo{}}, tt.readErr
				},
				SendWaitFn: func(
					context.Context,
					asynxModels.Command[domainRuntime.ArrowRuntime],
				) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
					return asynxModels.Event[domainRuntime.ArrowRuntime]{}, tt.sendErr
				},
			}

			err := newRepoWithAssembler(t, ax, successAssembler()).SettleDepSync(context.Background(), testNs(), nil)

			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}
