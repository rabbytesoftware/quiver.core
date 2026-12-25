//go:build windows

package folderrecord

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestReplaceFile(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(
			t *testing.T,
			to string,
		)
	}{
		{name: "nothing there yet", arrange: func(*testing.T, string) {}},
		{
			name: "an older file",
			arrange: func(t *testing.T, to string) {
				require.NoError(t, os.WriteFile(to, []byte("old"), 0o600))
			},
		},
		{
			name: "a read-only file",
			arrange: func(t *testing.T, to string) {
				require.NoError(t, os.WriteFile(to, []byte("old"), 0o400))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			from, to := filepath.Join(dir, "new"), filepath.Join(dir, "record")
			require.NoError(t, os.WriteFile(from, []byte("new"), 0o600))
			tt.arrange(t, to)

			require.NoError(t, replaceFile(from, to))

			got, err := os.ReadFile(to)
			require.NoError(t, err)
			assert.Equal(t, "new", string(got))
			assert.NoFileExists(t, from)
		})
	}
}

func TestReplaceFile_Failure(
	t *testing.T,
) {
	dir := t.TempDir()
	tests := []struct {
		name string
		from string
		to   string
	}{
		{name: "nothing to put there", from: filepath.Join(dir, "missing"), to: filepath.Join(dir, "record")},
		{name: "a name that is none", from: "a\x00b", to: filepath.Join(dir, "record")},
		{name: "a place that is none", from: filepath.Join(dir, "missing"), to: "a\x00b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Error(t, replaceFile(tt.from, tt.to))
		})
	}
}

func TestIsInUse(
	t *testing.T,
) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nothing wrong"},
		{name: "open in another program", err: windows.ERROR_SHARING_VIOLATION, want: true},
		{name: "locked by another program", err: windows.ERROR_LOCK_VIOLATION, want: true},
		{name: "being scanned", err: &os.PathError{Err: windows.ERROR_ACCESS_DENIED}, want: true},
		{name: "not there", err: windows.ERROR_FILE_NOT_FOUND},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isInUse(tt.err))
		})
	}
}
