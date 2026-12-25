//go:build windows

package workfs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func holdOpen(
	t *testing.T,
	path string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte("old"), 0o600))
	name, err := windows.UTF16PtrFromString(path)
	require.NoError(t, err)
	held, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, windows.CloseHandle(held)) })
}

func TestSwap_AFileInItIsOpen_SaysSo(
	t *testing.T,
) {
	root := t.TempDir()
	staged, dest := filepath.Join(root, "staged"), filepath.Join(root, "app")
	require.NoError(t, os.Mkdir(staged, 0o700))
	require.NoError(t, os.Mkdir(dest, 0o700))
	holdOpen(t, filepath.Join(dest, "app.exe"))

	err := Swap(staged, dest, filepath.Join(root, "aside"), os.Rename)

	require.ErrorIs(t, err, ErrInUse)
	assert.ErrorContains(t, err, dest)
}
