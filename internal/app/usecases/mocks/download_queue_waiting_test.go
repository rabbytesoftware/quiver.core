package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockDownloadQueue_Waiting(
	t *testing.T,
) {
	queue := &mocks.MockDownloadQueue{Err: assert.AnError}

	assert.Equal(t, assert.AnError, queue.AwaitClosing(t.Context(), "a", "h/u/r@stable"))
	assert.Equal(t, assert.AnError, queue.EndWait(t.Context(), "a"))

	assert.Equal(t, []string{"await closing", "end wait"}, queue.Calls)
}
