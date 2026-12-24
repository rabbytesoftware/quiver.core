package folderrecord

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHeldLocks_Release(
	t *testing.T,
) {
	released := []string{}
	held := heldLocks{
		func() { released = append(released, "first") },
		func() { released = append(released, "second") },
	}

	held.release()
	heldLocks{}.release()

	assert.Equal(t, []string{"first", "second"}, released)
}
