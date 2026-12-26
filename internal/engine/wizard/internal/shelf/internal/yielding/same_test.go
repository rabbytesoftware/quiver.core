package yielding

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

func TestGiveBack_WhatIsBackAlreadyIsNotTakenBySomebodyElse(
	t *testing.T,
) {
	d := newDesk(t)
	require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))
	d.write(t, "owner")

	require.NoError(t, d.giveBack(t, os.Rename))

	assert.Equal(t, "owner", d.content(t))
	kept, err := entriesIn(filepath.Join(d.owner.Workdir, aside, "1"))
	require.NoError(t, err)
	assert.Empty(t, kept)
}

func TestIsSame(
	t *testing.T,
) {
	root := t.TempDir()
	at := func(name string) string { return filepath.Join(root, name) }
	for name, content := range map[string]string{"file": "one", "copy": "one", "other": "two"} {
		require.NoError(t, os.WriteFile(at(name), []byte(content), 0o600))
	}
	require.NoError(t, os.Mkdir(at("folder"), 0o750))
	require.NoError(t, os.Symlink(at("file"), at("link")))
	require.NoError(t, os.Symlink(at("file"), at("link again")))
	require.NoError(t, os.Symlink(at("copy"), at("link elsewhere")))
	tests := map[string]struct {
		loc  string
		want bool
	}{
		"file/copy":           {"copy", true},
		"file/other":          {"other", false},
		"file/folder":         {"folder", false},
		"file/link":           {"link", false},
		"file/nobody":         {"nobody", false},
		"folder/file":         {"file", false},
		"folder/folder":       {"folder", false},
		"link/link again":     {"link again", true},
		"link/link elsewhere": {"link elsewhere", false},
		"link/file":           {"file", false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got, err := isSame(at(filepath.Dir(name)), at(tc.loc))

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestIsSame_WhatCannotBeRead(
	t *testing.T,
) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	_, locErr := isSame(file, filepath.Join(file, "under a file"))
	_, keptErr := isSame(filepath.Join(filepath.Dir(file), "nobody"), file)

	assert.Error(t, locErr)
	assert.Error(t, keptErr)
}
