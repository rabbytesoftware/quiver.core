//go:build !windows

package workfs

import (
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReasonOf_NobodyKeepsAFileFromBeingReplaced(
	t *testing.T,
) {
	for _, refusal := range []error{syscall.EACCES, syscall.EPERM, syscall.ETXTBSY} {
		assert.NoError(t, reasonOf(refusal), refusal)
	}
}
