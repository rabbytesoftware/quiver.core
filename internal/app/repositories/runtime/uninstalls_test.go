package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestAwaitUninstalled_EndsWithTheUninstallHoweverItEnds(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  func(t *testing.T, h *serverHost)
		want domain.ArrowState
	}{
		{"well", func(_ *testing.T, h *serverHost) { (<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess) }, domain.ArrowStateAbsent},
		{"with a failure", func(_ *testing.T, h *serverHost) { (<-h.runs).End(domainRuntime.ExecutionOutcomeFailed) }, domain.ArrowStateReady},
		{"by a reset", func(t *testing.T, h *serverHost) { require.NoError(t, h.repo.Forget(t.Context(), gameServer)) }, domain.ArrowStateAbsent},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := hostServer(t, &mocks.Netbridge{})
			over := h.awaitUninstall(t)

			tc.end(t, h)

			require.NoError(t, <-over)
			state, err := h.repo.GetState(t.Context(), gameServer)
			require.NoError(t, err)
			assert.Equal(t, tc.want, state)
		})
	}
}

func (h *serverHost) awaitUninstall(
	t *testing.T,
) <-chan error {
	t.Helper()
	h.be(t, domain.ArrowStateReady, nil)
	require.NoError(t, h.repo.BeginUninstall(t.Context(), gameServer, nil))
	over := make(chan error, 1)
	go func() { over <- h.repo.AwaitUninstalled(t.Context(), gameServer) }()
	return over
}
