package shutdown_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

func TestWaitFor_TheEnd(
	t *testing.T,
) {
	require.NoError(t, shutdown.WaitFor(t.Context(), func() {}))
}

func TestWaitFor_NoLongerThanItsContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	defer close(ended)

	require.ErrorIs(t, shutdown.WaitFor(ctx, func() {
		cancel()
		<-ended
	}), context.Canceled)
}
