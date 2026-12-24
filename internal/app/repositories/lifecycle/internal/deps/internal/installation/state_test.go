package installation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestStateNeedsInstall(
	t *testing.T,
) {
	testCases := []struct {
		state domain.ArrowState
		err   error
		want  bool
	}{
		{state: "", want: true},
		{state: domain.ArrowStateAbsent, want: true},
		{state: domain.ArrowStateInstalling, want: true},
		{state: domain.ArrowStateRemoved, want: true},
		{state: domain.ArrowStateReady},
		{state: domain.ArrowStateRunning},
		{state: domain.ArrowStateOutdated},
		{state: domain.ArrowStateUpdating},
		{state: domain.ArrowStateAbsent, err: assert.AnError},
	}
	runtimeAt := func(state domain.ArrowState, err error) *mocks.MockRuntime {
		return &mocks.MockRuntime{GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return state, err }}
	}
	for _, tc := range testCases {
		t.Run(string(tc.state), func(t *testing.T) {
			got, err := stateNeedsInstall(t.Context(), runtimeAt(tc.state, tc.err), "github.com/u/dep@v1")

			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}
