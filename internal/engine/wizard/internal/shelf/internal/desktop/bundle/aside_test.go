package bundle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/ownership"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func (f *fixture) runsFrom(
	used ...string,
) {
	running := map[string]bool{}
	for _, version := range used {
		running[version] = true
	}
	f.exposer.host.IsUsed = func(
		_ context.Context,
		folder string,
	) bool {
		version, err := os.ReadFile(filepath.Join(folder, "Contents", "version"))
		return err == nil && running[string(version)]
	}
}

func (f *fixture) placed(
	t *testing.T,
	version string,
) string {
	t.Helper()
	req, wd := f.Request(t, mocks.NsA)
	src := filepath.Join(wd, "Tool.app")
	mocks.WriteBundle(t, src, version)
	got, err := f.exposer.Place(t.Context(), req, domain.ExposeEntry{}, models.Candidate{Name: "Tool", Target: src})
	require.NoError(t, err)
	assert.Equal(t, version, mocks.ReadBundleVersion(t, got.Location))
	return got.Location
}

func (f *fixture) versionsIn(
	t *testing.T,
	folder string,
) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	versions := map[string]string{}
	for _, entry := range entries {
		versions[entry.Name()] = mocks.ReadBundleVersion(t, filepath.Join(folder, entry.Name()))
	}
	return versions
}

func TestPlace_TheOldAppRuns_ItsFilesStayUntilItHasEnded(
	t *testing.T,
) {
	f := newFixture(t)
	_, wd := f.Request(t, mocks.NsA)
	f.placed(t, "v1")

	f.runsFrom("v1", "v2")
	f.placed(t, "v2")
	assert.Equal(t, map[string]string{"Tool.app": "v2", "Tool.app.quiver-old2": "v1"}, f.versionsIn(t, f.Apps[0]))
	assert.Equal(t, []string{filepath.Join(f.Apps[0], "Tool.app.quiver-old2")}, f.exposer.Former(f.Layout(t), wd))
	assert.Empty(t, f.exposer.Former(f.Layout(t), filepath.Join(wd, "other")))

	f.placed(t, "v3")
	assert.Equal(t, map[string]string{"Tool.app": "v3", "Tool.app.quiver-old2": "v1", "Tool.app.quiver-old3": "v2"}, f.versionsIn(t, f.Apps[0]))

	f.runsFrom("v2")
	f.placed(t, "v4")
	assert.Equal(t, map[string]string{"Tool.app": "v4", "Tool.app.quiver-old3": "v2"}, f.versionsIn(t, f.Apps[0]))

	f.runsFrom()
	f.placed(t, "v5")
	assert.Equal(t, map[string]string{"Tool.app": "v5"}, f.versionsIn(t, f.Apps[0]))
	assert.Empty(t, f.exposer.Former(f.Layout(t), wd))
}

func TestRemove_TheAppRuns_ItsFilesStayUntilItHasEnded(
	t *testing.T,
) {
	f := newFixture(t)
	claim := models.NamespaceClaim(mocks.BareA)
	f.placed(t, "v1")
	foreign := filepath.Join(f.Apps[0], "Foreign.app.quiver-old")
	mocks.WriteBundle(t, foreign, "theirs")
	require.NoError(t, f.Tagger.Write(foreign, ownership.BundleTag(mocks.BareB, "/wd", "Foreign.app")))
	theirs := map[string]string{"Foreign.app.quiver-old": "theirs"}

	f.runsFrom("v1")
	require.NoError(t, f.exposer.Remove(t.Context(), f.Layout(t), claim, nil))
	assert.Equal(t, map[string]string{"Foreign.app.quiver-old": "theirs", "Tool.app.quiver-old2": "v1"}, f.versionsIn(t, f.Apps[0]))

	f.runsFrom()
	require.NoError(t, f.exposer.Remove(t.Context(), f.Layout(t), claim, nil))
	assert.Equal(t, theirs, f.versionsIn(t, f.Apps[0]))
}

func TestSetAside_ARenameThatFails_IsToldAndTheAppStays(
	t *testing.T,
) {
	f := newFixture(t)
	app := f.placed(t, "v1")
	refused := errors.New("refused")
	f.exposer.host.Rename = func(
		_ string,
		_ string,
	) error {
		return refused
	}

	require.ErrorIs(t, f.exposer.Remove(t.Context(), f.Layout(t), models.NamespaceClaim(mocks.BareA), nil), refused)
	assert.Equal(t, "v1", mocks.ReadBundleVersion(t, app))
}
