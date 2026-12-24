package netbridge

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type silentRouter struct {
	mocks.Router
}

func (*silentRouter) Available(
	ctx context.Context,
) bool {
	<-ctx.Done()
	return false
}

func TestCandidates_Answering_LeavesOutOneThatNeverAnswers(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		answering := &mocks.Router{}

		found := candidates{&silentRouter{}, answering}.answering(context.Background())

		assert.Equal(t, []strategies.Strategy{answering}, found)
	})
}
