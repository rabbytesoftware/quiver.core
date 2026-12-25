//go:build windows

package recording_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func holdAgainstRemoving(
	t *testing.T,
	path string,
) (letGo func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	require.NoError(t, err)
	held, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	require.NoError(t, err)
	return func() { require.NoError(t, windows.CloseHandle(held)) }
}

func TestRemove_AProgramHoldsTheFile_IsStillTrimmed(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789ab")
	letGo := holdAgainstRemoving(t, filepath.Join(folder, "one.log"))
	_, err := rec.RemoveUnwritten(nobodyRuns)
	require.ErrorIs(t, err, windows.ERROR_SHARING_VIOLATION)

	tick(t, rec)

	assert.Equal(t, map[string]string{"one.log": "", "one.old": "23456789ab"}, filesIn(t, folder))
	letGo()
	require.NoError(t, file.Close())
	remove(t, rec)
	assert.Empty(t, filesIn(t, folder))
}
