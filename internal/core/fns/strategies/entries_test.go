package strategies

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEntries(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "b"), nil, 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(folder, "a"), 0o700))

	entries, err := Entries(folder)

	require.NoError(t, err)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.Equal(t, []string{"a", "b"}, names)
}

func TestEntries_WhatIsNoFolder(
	t *testing.T,
) {
	folder := t.TempDir()
	file := filepath.Join(folder, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	testCases := []struct {
		name      string
		path      string
		isMissing bool
	}{
		{"nothing there", filepath.Join(folder, "missing"), true},
		{"a file", file, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := Entries(tc.path)

			require.Error(t, err)
			assert.Empty(t, entries)
			assert.Equal(t, tc.isMissing, errors.Is(err, fs.ErrNotExist))
		})
	}
}

func TestConfirmed(
	t *testing.T,
) {
	folder := t.TempDir()
	file := filepath.Join(folder, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	testCases := []struct {
		name string
		path string
		err  error
		want error
	}{
		{"nothing went wrong", folder, nil, nil},
		{"another failure", file, fs.ErrPermission, fs.ErrPermission},
		{"nothing there", filepath.Join(folder, "missing"), fs.ErrNotExist, fs.ErrNotExist},
		{"a file is there", file, fs.ErrNotExist, ErrNotAFolder},
		{"a folder that came meanwhile", folder, fs.ErrNotExist, fs.ErrNotExist},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, confirmed(tc.path, tc.err))
		})
	}
}
