package folderrecord

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

type closing struct {
	closed *[]string
	name   string
	err    error
}

func (c closing) Close() error {
	*c.closed = append(*c.closed, c.name)
	return c.err
}

func TestHeldLocks_Release_OneThatFailsKeepsNoOther(
	t *testing.T,
) {
	released := []string{}
	held := heldLocks{
		closing{closed: &released, name: "first", err: errors.New("closed before")},
		closing{closed: &released, name: "second"},
	}

	held.release()
	heldLocks{}.release()

	assert.Equal(t, []string{"first", "second"}, released)
}
