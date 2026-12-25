package archive_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
)

func writtenRun(
	t *testing.T,
	folder string,
	left programs,
) *os.File {
	t.Helper()
	a := archive.New(folder, half, left.isRunning)
	_, file, err := a.Begin(serve, "one")
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	require.NoError(t, a.NoteWriters(serve, "one", []domainRuntime.ProcessID{writer(1)}))
	_, err = file.WriteString("0123456789a")
	require.NoError(t, err)
	require.NoError(t, a.Tick())
	_, err = file.WriteString("bc")
	require.NoError(t, err)
	return file
}

func linkInto(
	t *testing.T,
	folder string,
	next string,
	files []string,
) {
	t.Helper()
	to := filepath.Join(folder, next, "_execute")
	writeAll(t, to, map[string]string{"latest.json": `{"run":"one"}`})
	for _, name := range files {
		require.NoError(t, os.Link(filepath.Join(folder, owner, "_execute", name), filepath.Join(to, name)))
	}
}

func TestRename_CoreEndedWhileBothNamesHadIt_GoesOnWhileAProgramStillWrites(
	t *testing.T,
) {
	tests := map[string][]string{
		"one file was linked":                  {"one.log"},
		"its label was missing":                {"one.log", "one.old"},
		"all were linked, no old name removed": {"one.log", "one.old", "one.json"},
	}
	for name, files := range tests {
		t.Run(name, func(t *testing.T) {
			folder, left := t.TempDir(), programs{writer(1): true}
			file := writtenRun(t, folder, left)
			linkInto(t, folder, "next", files)

			a := archive.New(folder, half, left.isRunning)
			_, err := file.WriteString("defghijkl")
			require.NoError(t, err)
			require.NoError(t, a.Tick())
			require.NoError(t, a.Rename(owner, "next"))
			require.NoError(t, a.Rename(owner, "next"))
			_, err = file.WriteString("m")
			require.NoError(t, err)
			require.NoError(t, a.Tick())

			_, text := read(t, a, archive.NewSlot("next", "_execute"))
			assert.Equal(t, "cdefghijklm", text)
			assert.Equal(t, []string{"next"}, names(t, folder))
			delete(left, writer(1))
			require.NoError(t, a.Tick())
			_, text = read(t, archive.New(folder, half, left.isRunning), archive.NewSlot("next", "_execute"))
			assert.Equal(t, "cdefghijklm", text)
		})
	}
}

func TestNew_TheSameRunInTwoFilesOfTheirOwn_KeepsBoth(
	t *testing.T,
) {
	folder := t.TempDir()
	for _, name := range []string{owner, "next"} {
		writeAll(t, filepath.Join(folder, name, "_execute"), map[string]string{"one.log": name, "latest.json": `{"run":"one"}`})
	}

	a := opened(folder)

	for _, name := range []string{owner, "next"} {
		_, text := read(t, a, archive.NewSlot(name, "_execute"))
		assert.Equal(t, name, text)
	}
}
