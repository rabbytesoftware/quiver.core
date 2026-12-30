package workfs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInside(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "wd")

	testCases := []struct {
		name string
		path string
		want bool
	}{
		{name: "child", path: filepath.Join(dir, "a", "b"), want: true},
		{name: "self", path: dir, want: true},
		{name: "dotted child", path: filepath.Join(dir, "..a"), want: true},
		{name: "parent", path: filepath.Dir(dir)},
		{name: "sibling", path: dir + "x"},
		{name: "escape", path: filepath.Join(dir, "..", "other")},
		{name: "relative", path: "rel"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Inside(dir, tc.path))
		})
	}
}

func TestRelocate(t *testing.T) {
	root := t.TempDir()
	from := filepath.Join(root, "wd", "Tool.app")
	to := filepath.Join(root, "Applications", "Tool.app")

	testCases := []struct {
		name string
		path string
		want string
	}{
		{name: "inside", path: filepath.Join(from, "Contents", "tool"), want: filepath.Join(to, "Contents", "tool")},
		{name: "itself", path: from, want: to},
		{name: "outside", path: filepath.Join(root, "wd", "tool"), want: filepath.Join(root, "wd", "tool")},
		{name: "empty", path: "", want: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Relocate(tc.path, from, to))
		})
	}
}

func TestSwap(t *testing.T) {
	testCases := []struct {
		name      string
		previous  bool
		staged    bool
		asideBusy bool
		wantErr   bool
		wantDest  string
	}{
		{name: "replaces the previous dest", previous: true, staged: true, wantDest: "v2"},
		{name: "fills an empty dest", staged: true, wantDest: "v2"},
		{name: "a failed move into place restores the previous dest", previous: true, wantErr: true, wantDest: "v1"},
		{name: "a failed move into place with no previous dest", wantErr: true},
		{name: "a previous dest that cannot move aside stays", previous: true, staged: true, asideBusy: true, wantErr: true, wantDest: "v1"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			staged := filepath.Join(dir, "staged")
			dest := filepath.Join(dir, "dest")
			aside := filepath.Join(dir, "aside")
			if tc.previous {
				writeVersion(t, dest, "v1")
			}
			if tc.staged {
				writeVersion(t, staged, "v2")
			}
			if tc.asideBusy {
				writeVersion(t, aside, "busy")
			}

			err := Swap(staged, dest, aside, os.Rename)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			if tc.wantDest == "" {
				assert.NoDirExists(t, dest)
				return
			}
			data, err := os.ReadFile(filepath.Join(dest, "version"))
			require.NoError(t, err)
			assert.Equal(t, tc.wantDest, string(data))
		})
	}
}

func writeVersion(
	t *testing.T,
	dir string,
	version string,
) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "version"), []byte(version), 0o600))
}

var errInUse = errors.New("in use")

func refuseAlways(
	_ string,
) error {
	return errInUse
}

func TestVacate(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		make      func(t *testing.T, path string)
		remove    func(path string) error
		rename    func(from, to string) error
		wantErr   error
		wantAside bool
		wantStays bool
	}{
		{name: "a file is removed", make: writeFile, remove: os.Remove, rename: os.Rename},
		{name: "nothing is there", make: func(*testing.T, string) {}, remove: os.Remove, rename: os.Rename},
		{name: "a file in use is put aside", make: writeFile, remove: refuseAlways, rename: os.Rename, wantAside: true},
		{
			name: "a file that can't be put aside stays", make: writeFile, remove: refuseAlways,
			rename:  func(_, _ string) error { return errInUse },
			wantErr: errInUse, wantStays: true,
		},
		{
			name: "a folder with something in it stays", make: func(t *testing.T, path string) { writeVersion(t, path, "v1") },
			remove: os.Remove, rename: os.Rename, wantErr: os.ErrExist, wantStays: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "tool")
			tc.make(t, path)

			err := Vacate(path, tc.remove, tc.rename)

			require.ErrorIs(t, err, tc.wantErr)
			_, statErr := os.Lstat(path)
			assert.Equal(t, tc.wantStays, statErr == nil)
			asides, globErr := filepath.Glob(filepath.Join(dir, ".tool"+AsideSuffix+"*"))
			require.NoError(t, globErr)
			assert.Equal(t, tc.wantAside, len(asides) == 1)
		})
	}
}

func writeFile(
	t *testing.T,
	path string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, nil, 0o600))
}

func TestSweepAsides_RemovesOnlyWhatWasPutAsideUnderAFreeName(
	t *testing.T,
) {
	dir := t.TempDir()
	kept := []string{"tool", ".tool" + AsideSuffix, "tool" + asideMarker + "X"}
	for _, name := range kept {
		writeFile(t, filepath.Join(dir, name))
	}
	writeFile(t, AsideOf(filepath.Join(dir, "tool")))
	writeVersion(t, AsideOf(filepath.Join(dir, "other")), "v1")

	SweepAsides(dir, os.ReadDir, os.RemoveAll)
	SweepAsides(filepath.Join(dir, "missing"), os.ReadDir, os.RemoveAll)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	left := make([]string, 0, len(entries))
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	assert.ElementsMatch(t, kept, left)
}
