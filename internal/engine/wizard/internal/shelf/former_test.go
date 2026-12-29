package shelf

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/ownership"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func desktopTool(
	path string,
) domain.Expose {
	return domain.Expose{Desktop: []domain.ExposeEntry{{Name: "Tool", Path: path}}}
}

func applied(
	t *testing.T,
	f *fixture,
	ns domain.Namespace,
	expose domain.Expose,
) Applied {
	t.Helper()
	done, err := f.shelf.Apply(t.Context(), ns, f.Workdir(t, ns), expose, domain.ArrowMedia{})
	require.NoError(t, err)
	return done
}

func TestShelf_Former_IsTheProgramAnotherVersionHadPlaced(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "linux")
	wd := f.Workdir(t, mocks.NsA)
	resolved, err := filepath.EvalSymlinks(wd)
	require.NoError(t, err)
	mocks.WriteFile(t, filepath.Join(wd, "tool-1"), "x", 0o755)
	mocks.WriteFile(t, filepath.Join(wd, "tool-2"), "x", 0o755)

	applied(t, f, mocks.NsA, desktopTool("${WORKDIR}/tool-1"))
	assert.Empty(t, f.shelf.Former(wd), "the first one replaces nothing")

	applied(t, f, mocks.NsA, desktopTool("${WORKDIR}/tool-2"))
	assert.Empty(t, f.shelf.Former(wd), "a file that is still there may be a command by now")
	require.NoError(t, os.Remove(filepath.Join(wd, "tool-1")))
	assert.Equal(t, []string{filepath.Join(resolved, "tool-1")}, f.shelf.Former(wd))

	applied(t, f, mocks.NsA, desktopTool("${WORKDIR}/tool-2"))
	assert.Equal(t, []string{filepath.Join(resolved, "tool-1")}, f.shelf.Former(wd), "the same one again replaces nothing")
}

func TestShelf_Former_AProgramOutsideTheArrow_IsNotKept(
	t *testing.T,
) {
	f := newFixture(t, "linux")
	wd := f.Workdir(t, mocks.NsA)
	require.NoError(t, mark(wd, formerMarker, filepath.Join(t.TempDir(), "tool")))

	assert.Empty(t, f.shelf.Former(wd))
}

func TestShelf_Former_AnAppMovedAsideWhileItRuns_IsAlsoTheArrowsOwn(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "darwin")
	f.shelf = New(WithSandboxHome(f.Home), withLayoutOf("darwin", f.Tagger), WithUse(func(
		_ context.Context,
		_ string,
	) bool {
		return true
	})).(*shelf)
	wd := f.Workdir(t, mocks.NsA)
	program := filepath.Join(wd, "Tool.app", "Contents", "MacOS", "tool")
	mocks.WriteFile(t, program, "v1", 0o755)
	app := applied(t, f, mocks.NsA, desktopTool("${WORKDIR}/Tool.app")).Entries[0].Location

	mocks.WriteFile(t, program, "v2", 0o755)
	applied(t, f, mocks.NsA, desktopTool("${WORKDIR}/Tool.app"))

	aside, err := filepath.EvalSymlinks(app + ".quiver-old2")
	require.NoError(t, err)
	assert.Equal(t, []string{aside}, f.shelf.Former(wd))

	require.NoError(t, f.shelf.Remove(t.Context(), wd))
	assert.NoDirExists(t, aside, "an uninstall leaves nothing")
	assert.NoDirExists(t, app)
}

func TestMarkApp_WhatCannotBeReadOrWritten_IsTold(
	t *testing.T,
) {
	unreadable, unwritable := t.TempDir(), t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(unreadable, appMarker), 0o700))
	require.NoError(t, mark(unwritable, appMarker, "one"))
	require.NoError(t, os.Mkdir(filepath.Join(unwritable, formerMarker), 0o700))

	assert.ErrorContains(t, markApp(unreadable, "two"), "which app it had")
	assert.ErrorContains(t, markApp(unwritable, "two"), formerMarker)
}

func TestMarkedIn_NoFolder_IsTold(
	t *testing.T,
) {
	_, err := markedIn(filepath.Join(t.TempDir(), "missing"), appMarker)

	assert.ErrorIs(t, err, os.ErrNotExist)
}

func withLayoutOf(
	goos string,
	tagger ownership.Tagger,
) Option {
	return func(
		c *config,
	) {
		c.goos, c.seams.Tagger = goos, tagger
	}
}
