package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestQueueOf_IsACopy(
	t *testing.T,
) {
	assert.Equal(t, downloadjob.Queue{}, queueOf(nil))
	current := fullQueue(true)

	copied := queueOf(current)
	copied.Jobs[0] = lastJob()

	assert.Equal(t, fullQueue(true), current)
}
