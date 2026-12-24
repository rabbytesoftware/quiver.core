package archive_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
)

type programs map[domainRuntime.ProcessID]bool

func (p programs) isRunning(
	process domainRuntime.ProcessID,
) bool {
	return p[process]
}

func writer(
	pid int,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{PID: pid, Birth: "born"}
}

func TestBegin_ProgramOfTheRunBeforeStillPrints_IsKeptToTheLimitUntilItEnds(
	t *testing.T,
) {
	folder, left := t.TempDir(), programs{writer(1): true}
	place := filepath.Join(folder, owner, "_execute")
	a := archive.New(folder, half, left.isRunning)
	_, file, err := a.Begin(serve, "one")
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	require.NoError(t, a.NoteWriters(serve, "one", []domainRuntime.ProcessID{writer(1)}))

	begin(t, a, serve, "two", "second")
	_, err = file.WriteString(strings.Repeat("x", 3*half))
	require.NoError(t, err)
	require.NoError(t, a.Tick())

	assert.Equal(t, []string{"latest.json", "one.json", "one.log", "one.old", "two.log"}, names(t, place))
	assertSize(t, filepath.Join(place, "one.log"), 0)
	assertSize(t, filepath.Join(place, "one.old"), half)
	_, text := read(t, a, serve)
	assert.Equal(t, "second", text)

	require.NoError(t, file.Close())
	delete(left, writer(1))
	require.NoError(t, a.Tick())
	assert.Equal(t, []string{"latest.json", "two.log"}, names(t, place))
}

func TestNoteWriters_AddsToThoseThatStillRun(
	t *testing.T,
) {
	left := programs{writer(1): true, writer(2): true, writer(3): true}
	a := archive.New(t.TempDir(), half, left.isRunning)
	begin(t, a, serve, "one", "first")
	require.NoError(t, a.NoteWriters(serve, "one", []domainRuntime.ProcessID{writer(1), writer(2)}))
	run, release, err := a.Hold(serve)
	require.NoError(t, err)
	defer release()
	delete(left, writer(1))

	require.NoError(t, a.NoteWriters(serve, "one", []domainRuntime.ProcessID{writer(3)}))

	assert.ElementsMatch(t, []domainRuntime.ProcessID{writer(2), writer(3)}, run.Writers())
	begin(t, a, serve, "two", "second")
	require.NoError(t, a.NoteWriters(serve, "one", []domainRuntime.ProcessID{writer(2)}))
	assert.ErrorIs(t, a.NoteWriters(serve, "three", nil), archive.ErrNoRun)
}
