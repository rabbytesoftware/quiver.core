package note_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output/internal/note"
)

func TestNote_IsKeptAndReplaced(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "note.json")
	want := note.Note{File: "a.log", Start: 7, Secrets: []string{"hunter22"}}

	require.NoError(t, note.Save(path, note.Note{File: "before"}))
	require.NoError(t, note.Save(path, want))

	got, err := note.Load(path)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestNote_WhatCannotBeUsed(
	t *testing.T,
) {
	folder := t.TempDir()
	broken := filepath.Join(folder, "broken")
	require.NoError(t, os.WriteFile(broken, []byte("{"), 0o600))
	taken := filepath.Join(folder, "taken")
	require.NoError(t, os.MkdirAll(filepath.Join(taken, "full"), 0o700))

	_, gone := note.Load(filepath.Join(folder, "gone"))
	_, unreadable := note.Load(broken)

	require.ErrorIs(t, gone, os.ErrNotExist)
	require.Error(t, unreadable)
	require.Error(t, note.Save(filepath.Join(folder, "no", "folder"), note.Note{}))
	require.Error(t, note.Save(taken, note.Note{}))
}
