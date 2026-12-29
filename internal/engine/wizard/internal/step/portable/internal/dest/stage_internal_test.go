package dest

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/unpack"
)

func TestUnitPaths_RejectsNamesOutsideDestination(t *testing.T) {
	testCases := []struct {
		name    string
		appName string
	}{
		{name: "empty", appName: ""},
		{name: "dot", appName: "."},
		{name: "dot-dot", appName: ".."},
		{name: "nested", appName: "a/b"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			to := filepath.Join(t.TempDir(), "to")

			final, staging, err := unitPaths(to, tc.appName)

			require.Error(t, err)
			assert.Empty(t, final)
			assert.Empty(t, staging)
		})
	}
}

func TestReplace_MissingStagingFails(
	t *testing.T,
) {
	to := t.TempDir()

	err := replace(t.Context(), filepath.Join(to, ".app.quiver-tmp"), filepath.Join(to, "app"), nobodyRunsFrom)

	require.Error(t, err)
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.NoDirExists(t, filepath.Join(to, "app"))
}

func TestRequireUnit_PermissionErrors(
	t *testing.T,
) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission bits do not block access here")
	}

	to := filepath.Join(t.TempDir(), "to")
	appDir := filepath.Join(to, "app")
	require.NoError(t, os.MkdirAll(appDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, unpack.LauncherName), []byte("x"), 0o600))
	require.NoError(t, os.Chmod(to, 0o400))
	t.Cleanup(func() { _ = os.Chmod(to, 0o755) })

	assert.ErrorIs(t, requireUnit(appDir, unpack.LauncherName), fs.ErrPermission)
}

func TestReplace_WhatWasThereCannotBeRemoved_TheNewOneIsInPlaceAllTheSame(
	t *testing.T,
) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission bits do not block access here")
	}
	to := t.TempDir()
	staging, place := filepath.Join(to, ".app.quiver-tmp"), filepath.Join(to, "app")
	stuck := filepath.Join(to, ".app.quiver-old", "usr")
	require.NoError(t, os.MkdirAll(staging, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(place, "usr"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(place, "usr", "lib"), []byte("x"), 0o600))
	require.NoError(t, os.Chmod(filepath.Join(place, "usr"), 0o500))
	t.Cleanup(func() { _ = os.Chmod(stuck, 0o755) })

	require.NoError(t, replace(t.Context(), staging, place, nobodyRunsFrom))

	assert.NoDirExists(t, filepath.Join(place, "usr"))
	assert.ErrorContains(t, clearLeftovers(t.Context(), staging, place, nobodyRunsFrom), "leftovers")
}

func nobodyRunsFrom(
	_ context.Context,
	_ string,
) bool {
	return false
}
