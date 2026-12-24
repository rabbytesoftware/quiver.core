package ended_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/ended"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const row = domain.Namespace("github.com/user/repo@v1.0.0")

func installing(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(asynxstore.New()).
		WithSnapshotStore(asynxstore.NewSnapshots()).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	_, err = ax.Send(t.Context(), commands.BeginInstall{Namespace: row})
	require.NoError(t, err)
	return ax
}

func TestListen_TellsOfEveryWayARunLeavesItsRow(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  asynxModels.Command[domainRuntime.ArrowRuntime]
		want domain.ArrowState
	}{
		{
			"it ended",
			commands.EndExecution{Namespace: row, Outcome: domainRuntime.ExecutionOutcomeSuccess},
			domain.ArrowStateReady,
		},
		{"what was left of it has ended", commands.RecoverInterrupted{Namespace: row}, domain.ArrowStateAbsent},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := installing(t)
			told, stop, err := ended.Listen(ax, row)
			require.NoError(t, err)
			defer stop()

			_, err = ax.Send(t.Context(), tc.end)

			require.NoError(t, err)
			assert.Equal(t, tc.want, (<-told).State)
		})
	}
}

func TestListen_CannotListen_LeavesNothingBehind(
	t *testing.T,
) {
	testCases := []struct {
		refused string
		stopped int
	}{
		{"runtime.ended." + row.String(), 0},
		{"runtime.recovered." + row.String(), 1},
	}
	for _, tc := range testCases {
		t.Run(tc.refused, func(t *testing.T) {
			stopped := new(int)
			ax := &appMocks.AsynxRuntime{ListenFn: refusing(tc.refused, stopped)}

			_, _, err := ended.Listen(ax, row)

			require.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, tc.stopped, *stopped)
		})
	}
}

func refusing(
	refused string,
	stopped *int,
) func(
	topic string,
	buffer int,
) (<-chan asynxModels.Event[domainRuntime.ArrowRuntime], func(), error) {
	return func(
		topic string,
		_ int,
	) (<-chan asynxModels.Event[domainRuntime.ArrowRuntime], func(), error) {
		if topic == refused {
			return nil, nil, assert.AnError
		}
		return make(chan asynxModels.Event[domainRuntime.ArrowRuntime]), func() { *stopped++ }, nil
	}
}
