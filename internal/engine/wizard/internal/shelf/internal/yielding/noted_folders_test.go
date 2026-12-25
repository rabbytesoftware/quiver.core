package yielding

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

func TestPutBack_OnlyFoldersInsideTheArrowsOwn(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		notes string
		want  []string
		fails bool
	}{
		{"its own", `["bin", "tools/bin"]`, []string{"bin", "tools/bin"}, false},
		{"one that is outside", `["../other/bin", "/usr/bin"]`, nil, false},
		{"what can't be read", `{`, nil, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			workdir, onPath := t.TempDir(), &names{}
			require.NoError(t, os.MkdirAll(filepath.Join(workdir, aside), 0o750))
			require.NoError(t, os.WriteFile(filepath.Join(workdir, aside, notesFile), []byte(tc.notes), 0o600))

			err := onPath.yielding(os.Rename).putBack(t.Context(), models.Layout{}, workdir, nil)

			assert.Equal(t, tc.fails, err != nil)
			assert.Equal(t, within(workdir, tc.want), onPath.path)
		})
	}
}

func within(
	workdir string,
	folders []string,
) (all []string) {
	for _, folder := range folders {
		all = append(all, filepath.Join(workdir, folder))
	}
	return all
}

func TestNoted_WithoutAFolder(
	t *testing.T,
) {
	folders, err := noted(t.TempDir())
	require.NoError(t, err)
	assert.Empty(t, folders)
	_, err = noted(filepath.Join(t.TempDir(), "gone"))
	require.Error(t, err)
}

func TestGiveBack_AFolderOnThePath(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		command string
		change  func(d desk, theirs string)
		stays   bool
		fails   bool
		kept    []string
	}{
		{"holds the same command", "Tool.EXE", func(desk, string) {}, false, false, []string{"tool"}},
		{"holds another command", "other.exe", func(desk, string) {}, true, false, nil},
		{"is gone", "tool.exe", func(_ desk, theirs string) { mustRemove(theirs) }, true, false, nil},
		{"can't be read", "tool.exe", func(_ desk, theirs string) { mustReplace(theirs) }, true, true, nil},
		{"can't be asked for", "tool.exe", func(d desk, _ string) { d.names.noFolders = assert.AnError }, true, true, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDesk(t)
			own := d.names.path[0]
			require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))
			theirs := d.exposeFolder(t, d.taker, tc.command)
			tc.change(d, theirs)

			err := d.giveBack(t, os.Rename, d.taker)

			assert.Equal(t, tc.fails, err != nil)
			assert.Equal(t, tc.stays, slices.Contains(d.names.path, theirs))
			assert.Equal(t, !tc.fails, slices.Contains(d.names.path, own))
			kept, err := noted(d.taker.Workdir)
			require.NoError(t, err)
			assert.Equal(t, tc.kept, kept)
		})
	}
}

func mustRemove(
	folder string,
) {
	if err := os.RemoveAll(folder); err != nil {
		panic(err)
	}
}

func mustReplace(
	folder string,
) {
	mustRemove(folder)
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		panic(err)
	}
}

func TestSetAside_FoldersAreNotedOnce(
	t *testing.T,
) {
	d := newDesk(t)
	yielding := d.names.yielding(os.Rename)
	require.NoError(t, yielding.SetAside(t.Context(), models.Layout{}, d.owner))
	again := d.exposeFolder(t, d.owner, "tool.exe")
	more := d.exposeFolder(t, d.owner, "more.exe")

	d.names.claimed = nil
	require.NoError(t, yielding.SetAside(t.Context(), models.Layout{}, d.owner))

	kept, err := noted(d.owner.Workdir)
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Base(again), filepath.Base(more)}, kept)
}
