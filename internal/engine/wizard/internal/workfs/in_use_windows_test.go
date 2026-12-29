//go:build windows

package workfs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
)

func TestReasonOf_SaysNoMoreThanIsKnown(
	t *testing.T,
) {
	tests := map[error]error{
		windows.ERROR_SHARING_VIOLATION: ErrInUse,
		windows.ERROR_LOCK_VIOLATION:    ErrInUse,
		windows.ERROR_ACCESS_DENIED:     ErrMayBeInUse,
		windows.ERROR_DISK_FULL:         nil,
	}
	for refusal, want := range tests {
		assert.Equal(t, want, reasonOf(refusal), refusal)
	}
}
