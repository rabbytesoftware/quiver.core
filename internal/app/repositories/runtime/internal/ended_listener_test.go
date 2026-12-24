package runtimeinternal_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestListenEnded_TellsOfEveryWayARunLeavesItsRow(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  asynxModels.Command[domainRuntime.ArrowRuntime]
		want domain.ArrowState
	}{
		{
			"it ended",
			commands.EndExecution{Namespace: testNs(), Outcome: domainRuntime.ExecutionOutcomeSuccess},
			domain.ArrowStateReady,
		},
		{"what was left of it has ended", commands.RecoverInterrupted{Namespace: testNs()}, domain.ArrowStateAbsent},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := newTestAsynxRuntime(t)
			seedInstallingRuntime(t, ax, testNs())
			told, stop, err := runtimeinternal.ListenEnded(ax, testNs())
			require.NoError(t, err)
			defer stop()

			_, err = ax.Send(t.Context(), tc.end)

			require.NoError(t, err)
			assert.Equal(t, tc.want, (<-told).State)
		})
	}
}

func TestListenEnded_CannotListen_LeavesNothingBehind(
	t *testing.T,
) {
	testCases := []struct {
		refused string
		stopped int
	}{
		{"runtime.ended." + testNs().String(), 0},
		{"runtime.recovered." + testNs().String(), 1},
	}
	for _, tc := range testCases {
		t.Run(tc.refused, func(t *testing.T) {
			stopped := new(int)
			ax := &appMocks.AsynxRuntime{ListenFn: refusing(tc.refused, stopped)}

			_, _, err := runtimeinternal.ListenEnded(ax, testNs())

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
