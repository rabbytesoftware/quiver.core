package archive_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
)

func TestRemove_TakesEveryMethodOfTheArrowAlone(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	begin(t, a, serve, "one", "serving")
	begin(t, a, archive.NewSlot(owner, "backup"), "two", "saving")
	other := archive.NewSlot("other", "_execute")
	begin(t, a, other, "three", "other")

	require.NoError(t, a.Remove(owner))
	require.NoError(t, a.Remove(owner))

	assert.Equal(t, []string{"other"}, names(t, folder))
	_, text := read(t, a, other)
	assert.Equal(t, "other", text)
}

func TestRemove_FilesCannotGoYet_TriesAgainOnTheNextTick(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	begin(t, a, serve, "one", "serving")
	stuck := filepath.Join(folder, owner, "_execute", "one.old")
	require.NoError(t, os.MkdirAll(filepath.Join(stuck, "inside"), 0o700))

	require.NoError(t, a.Remove(owner))
	require.NoError(t, a.Tick())
	require.DirExists(t, stuck)

	require.NoError(t, os.RemoveAll(stuck))
	require.NoError(t, a.Tick())

	assert.Empty(t, names(t, folder))
}

func TestRemove_CannotBeForgotten_StaysReadable(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	begin(t, a, serve, "one", "serving")
	named := filepath.Join(folder, owner, "_execute", "latest.json")
	require.NoError(t, os.Remove(named))
	require.NoError(t, os.MkdirAll(filepath.Join(named, "inside"), 0o700))

	require.ErrorContains(t, a.Remove(owner), "archive: forget")

	_, text := read(t, a, serve)
	assert.Equal(t, "serving", text)
}

func TestRename_TakesTheRunsAlongAndReplacesWhatWasInTheirPlace(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	begin(t, a, serve, "one", "serving")
	begin(t, a, archive.NewSlot("next", "_execute"), "stale", "stale")
	run, release, err := a.Hold(serve)
	require.NoError(t, err)
	defer release()

	require.NoError(t, a.Rename(owner, "next"))
	require.NoError(t, a.Rename(owner, "next"))
	require.NoError(t, a.Rename("next", "next"))

	assert.Equal(t, []string{"next"}, names(t, folder))
	assert.Equal(t, []string{"_execute"}, names(t, filepath.Join(folder, "next")))
	id, text := read(t, archive.New(folder, half, nobodyRuns), archive.NewSlot("next", "_execute"))
	assert.Equal(t, []string{"one", "serving"}, []string{id, text})
	still, _, err := run.Read(0, 100)
	require.NoError(t, err)
	assert.Equal(t, "serving", string(still))
}

func opened(
	folder string,
) archive.Archive {
	return archive.New(folder, half, nobodyRuns)
}

func TestRename_AgainAfterAHalfDoneOne_LosesNothing(
	t *testing.T,
) {
	tests := map[string]func(
		folder string,
		a archive.Archive,
	) archive.Archive{
		"at once":         func(_ string, a archive.Archive) archive.Archive { return a },
		"after a restart": func(folder string, _ archive.Archive) archive.Archive { return opened(folder) },
	}
	for name, again := range tests {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			a := opened(folder)
			begin(t, a, serve, "one", "serving")
			begin(t, a, archive.NewSlot(owner, "backup"), "two", "saving")
			blocked := filepath.Join(folder, "next", "backup", "two.log")
			require.NoError(t, os.MkdirAll(filepath.Join(blocked, "inside"), 0o700))
			require.Error(t, a.Rename(owner, "next"))
			require.NoError(t, os.RemoveAll(blocked))

			a = again(folder, a)
			require.NoError(t, a.Rename(owner, "next"))
			require.NoError(t, a.Rename(owner, "next"))

			_, serving := read(t, a, archive.NewSlot("next", "_execute"))
			_, saving := read(t, a, archive.NewSlot("next", "backup"))
			assert.Equal(t, []string{"serving", "saving"}, []string{serving, saving})
			assert.Equal(t, []string{"next"}, names(t, folder))
		})
	}
}

func TestRename_CoreEndedBetweenTheFilesOfOneMethod_LosesNothing(
	t *testing.T,
) {
	const latest = `{"run":"one"}`
	tests := map[string]struct {
		before map[string]string
		after  map[string]string
	}{
		"only named in the new place": {
			before: map[string]string{"one.log": "new", "one.old": "older ", "latest.json": latest},
			after:  map[string]string{"latest.json": latest},
		},
		"the older half was copied only": {
			before: map[string]string{"one.log": "new", "one.old": "older ", "latest.json": latest},
			after:  map[string]string{"one.old": "older ", "latest.json": latest},
		},
		"one file is there too": {
			before: map[string]string{"one.log": "new", "one.old": "older ", "latest.json": latest},
			after:  map[string]string{"one.log": "new", "latest.json": latest},
		},
		"every file is there and the old names go": {
			before: map[string]string{"one.old": "older ", "latest.json": latest},
			after:  map[string]string{"one.log": "new", "one.old": "older ", "latest.json": latest},
		},
		"only the old place is still named": {
			before: map[string]string{"latest.json": latest},
			after:  map[string]string{"one.log": "new", "one.old": "older ", "latest.json": latest},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			writeAll(t, filepath.Join(folder, owner, "_execute"), tt.before)
			writeAll(t, filepath.Join(folder, "next", "_execute"), tt.after)

			a := opened(folder)
			require.NoError(t, a.Rename(owner, "next"))

			id, text := read(t, a, archive.NewSlot("next", "_execute"))
			assert.Equal(t, []string{"one", "older new"}, []string{id, text})
			assert.Equal(t, []string{"next"}, names(t, folder))
		})
	}
}

func writeAll(
	t *testing.T,
	folder string,
	files map[string]string,
) {
	t.Helper()
	require.NoError(t, os.MkdirAll(folder, 0o700))
	for name, text := range files {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600))
	}
}

func TestRename_CannotBeDone_KeepsItUnderTheOldName(
	t *testing.T,
) {
	tests := map[string]string{
		"a file where the folder belongs": "next",
		"it can't be named":               filepath.Join("next", "_execute", "latest.json.new", "inside"),
		"a file can't be moved":           filepath.Join("next", "_execute", "one.log", "inside"),
	}

	for name, taken := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			a := archive.New(folder, half, nobodyRuns)
			begin(t, a, serve, "one", "serving")
			take(t, folder, taken)

			require.Error(t, a.Rename(owner, "next"))

			_, text := read(t, a, serve)
			assert.Equal(t, "serving", text)
			_, _, err := a.Hold(archive.NewSlot("next", "_execute"))
			assert.ErrorIs(t, err, archive.ErrNoRun)
		})
	}
}

func lose(
	t *testing.T,
	folder string,
	a archive.Archive,
) {
	t.Helper()
	take(t, folder, filepath.Join(owner, "_execute", "one.log"))
	_, _, err := a.Begin(serve, "one")
	require.Error(t, err)
}

func TestRename_ARunWithoutItsOutput_IsStillSaid(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	lose(t, folder, a)

	require.NoError(t, a.Rename(owner, "next"))

	var lost *archive.LostError
	_, _, err := a.Hold(serve)
	assert.False(t, errors.As(err, &lost))
	_, _, err = a.Hold(archive.NewSlot("next", "_execute"))
	assert.ErrorAs(t, err, &lost)
}

func TestRemove_ARunWithoutItsOutput_IsForgotten(
	t *testing.T,
) {
	folder := t.TempDir()
	a := archive.New(folder, half, nobodyRuns)
	lose(t, folder, a)

	require.NoError(t, a.Remove(owner))

	var lost *archive.LostError
	_, _, err := a.Hold(serve)
	require.ErrorIs(t, err, archive.ErrNoRun)
	assert.False(t, errors.As(err, &lost))
}
