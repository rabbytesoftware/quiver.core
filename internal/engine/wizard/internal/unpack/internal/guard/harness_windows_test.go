//go:build windows

package guard_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func holdOpen(
	t *testing.T,
	path string,
) (whoReplacesItIsTold error) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	require.NoError(t, err)
	held, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, windows.CloseHandle(held)) })
	return workfs.ErrInUse
}
