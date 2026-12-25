//go:build windows

package guard_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func TestGuard_File_AnotherProgramHasItOpen_SaysSo(
	t *testing.T,
) {
	g, dest := openGuardWithFile(t)
	name, err := windows.UTF16PtrFromString(filepath.Join(dest, "plain"))
	require.NoError(t, err)
	held, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	require.NoError(t, err)
	defer func() { assert.NoError(t, windows.CloseHandle(held)) }()

	err = g.File(t.Context(), "plain", 0o644, strings.NewReader("new"))

	require.ErrorIs(t, err, workfs.ErrInUse)
	assert.ErrorContains(t, err, "replace plain")
	assert.NotContains(t, err.Error(), "file exists")
}
