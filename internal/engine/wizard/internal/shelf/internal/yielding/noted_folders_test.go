package yielding

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

			err := onPath.yielding(os.Rename).putBack(t.Context(), workdir)

			assert.Equal(t, tc.fails, err != nil)
			assert.Equal(t, within(workdir, tc.want), onPath.putBack)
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
