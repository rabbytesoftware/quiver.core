package bracket

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func resetFrom(
	t *testing.T,
	state domain.ArrowState,
	afterStop domain.ArrowState,
	endErr error,
) []string {
	t.Helper()
	var calls []string
	ended := make(chan domainRuntime.ArrowRuntime, 1)
	rt := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return state, nil },
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return ended, func() {}, nil
		},
		BeginStopFn: func(context.Context, domain.Namespace) error {
			calls = append(calls, "stop")
			ended <- domainRuntime.ArrowRuntime{State: afterStop}
			return nil
		},
		EndProgramFn: func(context.Context, domain.Namespace) error {
			calls = append(calls, "end")
			return endErr
		},
		ForgetFn: func(context.Context, domain.Namespace) error {
			calls = append(calls, "forget")
			return nil
		},
	}
	require.NoError(t, newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).Reset(context.Background(), "github.com/u/r@v1"))
	return calls
}

func TestReset_EndsTheProgramFirstAndForgetsInAnyCase(
	t *testing.T,
) {
	const running, ready = domain.ArrowStateRunning, domain.ArrowStateReady
	testCases := []struct {
		name      string
		state     domain.ArrowState
		afterStop domain.ArrowState
		endErr    error
		want      []string
	}{
		{name: "running", state: running, afterStop: ready, want: []string{"stop", "end", "forget"}},
		{name: "detached", state: domain.ArrowStateDetached, afterStop: ready, want: []string{"stop", "end", "forget"}},
		{name: "the stop fails", state: running, afterStop: running, want: []string{"stop", "forget"}},
		{name: "installing", state: domain.ArrowStateInstalling, want: []string{"end", "forget"}},
		{name: "its program can't be ended", state: domain.ArrowStateStopping, endErr: errors.New("still runs"), want: []string{"end", "forget"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, resetFrom(t, tc.state, tc.afterStop, tc.endErr))
		})
	}
}
