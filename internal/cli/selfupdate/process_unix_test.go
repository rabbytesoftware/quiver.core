//go:build !windows

package selfupdate

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDetachAttempts_UnixHasOne(
	t *testing.T,
) {
	assert.Len(t, detachAttempts(), 1)
}
