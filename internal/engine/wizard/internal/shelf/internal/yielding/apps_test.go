package yielding

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

func TestAppsAside_OnlyAppsCount(
	t *testing.T,
) {
	workdir := t.TempDir()
	none, err := AppsAside(workdir)
	require.NoError(t, err)
	app := filepath.Join(workdir, aside, "1", "kept", "Tool.app")
	require.NoError(t, os.MkdirAll(app, 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(workdir, aside, "0", "kept", "tool"), 0o750))
	require.NoError(t, note(workdir, []string{"bin"}))

	apps, err := AppsAside(workdir)

	require.NoError(t, err)
	assert.Empty(t, none)
	assert.Equal(t, []string{app}, apps)
}

func TestAppsAside_CannotBeListed(
	t *testing.T,
) {
	for _, file := range []string{aside, filepath.Join(aside, "1")} {
		t.Run(file, func(
			t *testing.T,
		) {
			path := filepath.Join(t.TempDir(), file)
			workdir := filepath.Clean(path[:len(path)-len(file)])
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
			require.NoError(t, os.WriteFile(path, nil, 0o600))

			_, err := AppsAside(workdir)

			assert.ErrorContains(t, err, "which apps are set aside")
		})
	}
}

func TestGiveBack_ALinkIntoWhatIsTakenThatCannotGo_NothingIsTaken(
	t *testing.T,
) {
	d := newDesk(t)
	require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))
	require.NoError(t, os.Mkdir(d.name, 0o750))
	link := filepath.Join(filepath.Dir(d.name), "link")
	require.NoError(t, os.Symlink(filepath.Join(d.name, "program"), link))
	d.names.claimed[d.taker] = []string{d.name, link}

	err := d.giveBack(t, refuse, d.taker)

	require.ErrorIs(t, err, assert.AnError)
	assert.DirExists(t, d.name)
	assert.True(t, isLinkInto(link, d.name))
}
