package archive_test

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

const (
	half  = 10
	owner = "arrow"
)

var serve = archive.NewSlot(owner, "_execute")

func nobodyRuns(
	domainRuntime.ProcessID,
) bool {
	return false
}

func begin(
	t *testing.T,
	a archive.Archive,
	slot archive.Slot,
	run string,
	text string,
) {
	t.Helper()
	_, file, err := a.Begin(slot, run)
	require.NoError(t, err)
	_, err = file.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

func read(
	t *testing.T,
	a archive.Archive,
	slot archive.Slot,
) (string, string) {
	t.Helper()
	run, release, err := a.Hold(slot)
	require.NoError(t, err)
	defer release()
	kept, err := run.Last(recording.Part{To: math.MaxInt64, Lines: 100, Bytes: 100})
	require.NoError(t, err)
	return run.ID, string(kept.Text)
}

func assertSize(
	t *testing.T,
	path string,
	want int64,
) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, want, info.Size())
}

func names(
	t *testing.T,
	folder string,
) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	found := make([]string, 0, len(entries))
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	return found
}

func TestBegin_NextRun_TakesNothingFromWhoStillReads(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	begin(t, a, serve, "one", "first")
	run, release, err := a.Hold(serve)
	require.NoError(t, err)

	begin(t, a, serve, "two", "second")
	require.NoError(t, a.Tick())

	_, isOver := run.End()
	assert.True(t, isOver)
	text, _, err := run.Read(0, 100)
	require.NoError(t, err)
	assert.Equal(t, "first", string(text))
	id, now := read(t, a, serve)
	assert.Equal(t, []string{"two", "second"}, []string{id, now})
	release()
	assert.Equal(t, []string{"latest.json", "two.log"}, names(t, filepath.Join(folder, owner, "_execute")))
}

func TestBegin_CannotBeKept_Fails(
	t *testing.T,
) {
	tests := map[string]struct {
		taken string
		want  string
	}{
		"a file where the folder belongs": {owner, "archive: folder"},
		"the run was already begun":       {filepath.Join(owner, "_execute", "one.log"), "recording: create"},
		"it can't be named":               {filepath.Join(owner, "_execute", "latest.json.new", "inside"), "note: write"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			a := archive.New(folder, half, nobodyRuns)
			take(t, folder, tc.taken)

			_, file, err := a.Begin(serve, "one")

			require.ErrorContains(t, err, tc.want)
			assert.Nil(t, file)
			_, _, err = a.Hold(serve)
			assert.ErrorIs(t, err, archive.ErrNoRun)
		})
	}
}

func take(
	t *testing.T,
	folder string,
	name string,
) {
	t.Helper()
	path := filepath.Join(folder, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, nil, 0o600))
}

func TestBegin_CannotBeKept_NoRunBeforeItIsShownAsTheLast(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	begin(t, a, serve, "one", "first")
	take(t, folder, filepath.Join(owner, "_execute", "two.log"))

	_, _, err := a.Begin(serve, "two")

	require.ErrorIs(t, err, fs.ErrExist)
	_, _, err = a.Hold(serve)
	require.ErrorIs(t, err, archive.ErrNoRun)
	lost, ok := errors.AsType[*archive.LostError](err)
	require.True(t, ok)
	require.ErrorIs(t, lost.Reason(), fs.ErrExist)
	assert.Equal(t, []string{"two.log"}, names(t, filepath.Join(folder, owner, "_execute")))
	_, _, err = archive.New(folder, half, nobodyRuns).Hold(serve)
	require.ErrorIs(t, err, archive.ErrNoRun)
	begin(t, a, serve, "three", "third")
	id, text := read(t, a, serve)
	assert.Equal(t, []string{"three", "third"}, []string{id, text})
}

func TestFinish_OnlyTheRunThatIsMeant(
	t *testing.T,
) {
	a := archive.New(t.TempDir(), half, nobodyRuns)
	begin(t, a, serve, "one", "")
	run, release, err := a.Hold(serve)
	require.NoError(t, err)
	defer release()

	a.Finish(serve, "another")
	a.Finish(archive.NewSlot("nobody", "_execute"), "one")
	_, isOver := run.End()
	assert.False(t, isOver)

	a.Finish(serve, "one")
	_, isOver = run.End()
	assert.True(t, isOver)

	require.NoError(t, a.Resume(serve, "one"))
	_, isOver = run.End()
	assert.False(t, isOver)
	assert.ErrorIs(t, a.Resume(serve, "another"), archive.ErrNoRun)
}

func TestTick_LimitCannotBeKept_SaysSo(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	begin(t, a, serve, "one", "0123456789ab")
	take(t, folder, filepath.Join(owner, "_execute", "one.tmp", "inside"))

	assert.ErrorContains(t, a.Tick(), "recording: older half")
}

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
