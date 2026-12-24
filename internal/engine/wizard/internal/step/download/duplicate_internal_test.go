package download

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDuplicate_IsAFileOfItsOwn(
	t *testing.T,
) {
	testCases := []struct {
		name string
		make func(
			ctx context.Context,
			from string,
			to string,
		) error
	}{
		{"the way this machine prefers", duplicate},
		{"copied", copyFile},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			held := keptFile(t, "tool")
			taken := filepath.Join(t.TempDir(), "taken")

			require.NoError(t, tc.make(t.Context(), held.path(), taken))

			require.NoError(t, held.forget())
			assert.Equal(t, "tool", contentAt(t, taken))
		})
	}
}

func TestCopyFile_Fails(
	t *testing.T,
) {
	held := keptFile(t, "tool")
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, copyFile(cancelled, held.path(), filepath.Join(t.TempDir(), "taken")), context.Canceled)
	require.ErrorIs(t, copyFile(t.Context(), held.path(), filepath.Join(t.TempDir(), "gone", "taken")), fs.ErrNotExist)
	require.ErrorIs(t, copyFile(t.Context(), held.path()+"s", filepath.Join(t.TempDir(), "taken")), fs.ErrNotExist)
}
