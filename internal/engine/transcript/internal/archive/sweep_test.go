package archive_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
)

func TestNew_AfterACrash_KeepsOnlyTheLastRunOfEachMethod(
	t *testing.T,
) {
	folder := t.TempDir()
	begin(t, archive.New(folder, half, nobodyRuns), serve, "one", "serving")
	place := filepath.Join(folder, owner, "_execute")
	for _, name := range []string{"zero.log", "zero.old", "latest.json.new"} {
		take(t, place, name)
	}
	take(t, folder, "a file")
	take(t, folder, filepath.Join("unnamed", "_execute", "one.log"))

	a := archive.New(folder, half, nobodyRuns)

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
	begin(t, archive.New(folder, half, nobodyRuns), serve, "one", "serving")
	place := filepath.Join(folder, owner, "_execute")
	require.NoError(t, os.WriteFile(filepath.Join(place, "latest.json"), []byte("{"), 0o600))

	a := archive.New(folder, half, nobodyRuns)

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
	begin(t, archive.New(folder, half, nobodyRuns), serve, "one", "serving")
	require.NoError(t, os.Remove(filepath.Join(folder, owner, "_execute", "one.log")))

	_, _, err := archive.New(folder, half, nobodyRuns).Hold(serve)

	require.ErrorIs(t, err, archive.ErrNoRun)
	assert.Empty(t, names(t, folder))
}

func TestNew_ProgramsWerePrintingWhenCoreEnded_GoesOnKeepingTheLimit(
	t *testing.T,
) {
	folder, left := t.TempDir(), programs{writer(1): true, writer(2): true}
	place := filepath.Join(folder, owner, "_execute")
	before := archive.New(folder, half, left.isRunning)
	_, file, err := before.Begin(serve, "one")
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	require.NoError(t, before.NoteWriters(serve, "one", []domainRuntime.ProcessID{writer(1)}))
	begin(t, before, serve, "two", "second")
	require.NoError(t, before.NoteWriters(serve, "two", []domainRuntime.ProcessID{writer(2)}))
	require.NoError(t, before.Remove(owner))

	after := archive.New(folder, half, left.isRunning)
	_, err = file.WriteString(strings.Repeat("x", 3*half))
	require.NoError(t, err)
	require.NoError(t, after.Tick())

	assert.Equal(t, []string{"one.json", "one.log", "one.old", "two.json", "two.log"}, names(t, place))
	assertSize(t, filepath.Join(place, "one.log"), 0)
	_, _, err = after.Hold(serve)
	require.ErrorIs(t, err, archive.ErrNoRun)

	require.NoError(t, file.Close())
	clear(left)
	require.NoError(t, after.Tick())
	assert.Empty(t, names(t, folder))
}

func TestNew_TheProgramsEndedMeanwhile_KeepsOnlyTheLastRun(
	t *testing.T,
) {
	folder, left := t.TempDir(), programs{writer(1): true}
	before := archive.New(folder, half, left.isRunning)
	begin(t, before, serve, "one", "first")
	require.NoError(t, before.NoteWriters(serve, "one", []domainRuntime.ProcessID{writer(1)}))
	begin(t, before, serve, "two", "second")
	require.NoError(t, before.NoteWriters(serve, "two", []domainRuntime.ProcessID{writer(1)}))
	clear(left)

	id, text := read(t, archive.New(folder, half, left.isRunning), serve)

	assert.Equal(t, []string{"two", "second"}, []string{id, text})
	assert.Equal(t, []string{"latest.json", "two.json", "two.log"}, names(t, filepath.Join(folder, owner, "_execute")))
}
