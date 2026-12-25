package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockDownloadQueue_RecordFailure(
	t *testing.T,
) {
	queue := &mocks.MockDownloadQueue{Err: assert.AnError}

	err := queue.RecordFailure(t.Context(), "a", assert.AnError)

	assert.Equal(t, assert.AnError, err)
	assert.Equal(t, []string{"record failure"}, queue.Calls)
}
