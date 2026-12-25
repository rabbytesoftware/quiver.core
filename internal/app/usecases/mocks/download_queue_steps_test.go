package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockDownloadQueue_RecordSteps(
	t *testing.T,
) {
	queue := &mocks.MockDownloadQueue{Err: assert.AnError}

	err := queue.RecordSteps(t.Context(), "a")

	assert.Equal(t, assert.AnError, err)
	assert.Equal(t, []string{"record steps"}, queue.Calls)
}
