//go:build !windows

package folderrecord

import (
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFoldersCannotSync(
	t *testing.T,
) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "synced", err: nil, want: false},
		{name: "a network drive", err: &os.PathError{Op: "sync", Err: syscall.EINVAL}, want: true},
		{name: "a drive without it", err: &os.PathError{Op: "sync", Err: syscall.ENOTSUP}, want: true},
		{name: "a failing drive", err: &os.PathError{Op: "sync", Err: syscall.EIO}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, foldersCannotSync(tt.err))
		})
	}
}
