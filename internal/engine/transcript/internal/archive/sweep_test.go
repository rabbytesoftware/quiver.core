package archive_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
)

func TestNew_AfterACrash_KeepsOnlyTheLastRunOfEachMethod(
	t *testing.T,
) {
	folder := t.TempDir()
	begin(t, archive.New(folder, half), serve, "one", "serving")
	place := filepath.Join(folder, owner, "_execute")
	for _, name := range []string{"zero.log", "zero.old", "latest.json.new"} {
		take(t, place, name)
	}
	take(t, folder, "a file")
	take(t, folder, filepath.Join("unnamed", "_execute", "one.log"))

	a := archive.New(folder, half)

	assert.Equal(t, []string{"latest.json", "one.log"}, names(t, place))
	assert.Equal(t, []string{"a file", owner}, names(t, folder))
	run, release, err := a.Hold(serve)
	require.NoError(t, err)
	defer release()
	_, isOver := run.End()
	assert.True(t, isOver)
	_, text := read(t, a, serve)
	assert.Equal(t, "serving", text)
}

func TestNew_NameIsUnreadable_IsNoOutputUntilTheRunIsTakenBack(
	t *testing.T,
) {
	folder := t.TempDir()
	begin(t, archive.New(folder, half), serve, "one", "serving")
	place := filepath.Join(folder, owner, "_execute")
	require.NoError(t, os.WriteFile(filepath.Join(place, "latest.json"), []byte("{"), 0o600))

	a := archive.New(folder, half)

	_, _, err := a.Hold(serve)
	require.ErrorIs(t, err, archive.ErrNoRun)
	require.ErrorIs(t, a.Resume(serve, "two"), archive.ErrNoRun)
	require.NoError(t, a.Resume(serve, "one"))
	_, text := read(t, a, serve)
	assert.Equal(t, "serving", text)
	assert.Equal(t, []string{"latest.json", "one.log"}, names(t, place))
}

func TestNew_LastRunHasNoFile_IsNoOutput(
	t *testing.T,
) {
	folder := t.TempDir()
	begin(t, archive.New(folder, half), serve, "one", "serving")
	require.NoError(t, os.Remove(filepath.Join(folder, owner, "_execute", "one.log")))

	_, _, err := archive.New(folder, half).Hold(serve)

	require.ErrorIs(t, err, archive.ErrNoRun)
	assert.Empty(t, names(t, folder))
}
