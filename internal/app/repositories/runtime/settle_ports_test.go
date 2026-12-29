package runtime_test

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/char2cs/asynx"
	asynxstore "github.com/char2cs/asynx/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type heldRead struct {
	asynx.Asynx[domainRuntime.ArrowRuntime]
	isHeld atomic.Bool
	read   chan struct{}
	goOn   chan struct{}
}

func (h *heldRead) Get(
	ctx context.Context,
	id string,
) (domainRuntime.ArrowRuntime, error) {
	row, err := h.Asynx.Get(ctx, id)
	if h.isHeld.CompareAndSwap(true, false) {
		close(h.read)
		<-h.goOn
	}
	return row, err
}

func TestSettlePorts_ARunThatBeginsMeanwhile_HasItsPortsOpen(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		rows, err := asynx.New[domainRuntime.ArrowRuntime]().
			WithEventStore(asynxstore.New()).
			WithSnapshotStore(asynxstore.NewSnapshots()).
			Build()
		require.NoError(t, err)
		held := &heldRead{Asynx: rows, read: make(chan struct{}), goOn: make(chan struct{})}
		h := hostServerOver(t, &mocks.Netbridge{}, held)
		h.be(t, domain.ArrowStateReady, nil)
		settled, begun := make(chan error, 1), make(chan error, 1)

		held.isHeld.Store(true)
		go func() { settled <- h.repo.SettlePorts(t.Context(), gameServer) }()
		<-held.read
		go func() { begun <- h.begin(t, domain.MethodExecute) }()
		synctest.Wait()
		close(held.goOn)

		require.NoError(t, <-settled)
		require.NoError(t, <-begun)
		synctest.Wait()
		assert.Equal(t, []string{"GAME_PORT"}, h.nb.Open(gameServer.String()))
		(<-h.runs).End(domainRuntime.ExecutionOutcomeSuccess)
		synctest.Wait()
		require.NoError(t, h.repo.Shutdown(t.Context()))
	})
}
