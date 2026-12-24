package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func openAdapters(
	t *testing.T,
	home string,
) *adapter.Container {
	t.Helper()
	adapters, err := adapter.New(adapter.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, adapters.Close()) })
	return adapters
}

func openUnreadable(
	t *testing.T,
	home string,
) *adapter.Container {
	t.Helper()
	adapters := openAdapters(t, home)
	require.NoError(t, adapters.Download.Events.Atomically(t.Context(), func(tx asynxModels.Tx) error {
		return tx.Append(t.Context(), "events:local", 1, []byte("not a fact"))
	}))
	return adapters
}

func TestNewDownloads_FactsThatCannotBeRead_AreSetAsideForAnEmptyQueue(
	t *testing.T,
) {
	home := t.TempDir()
	adapters := openUnreadable(t, home)

	ax, root, err := newDownloads(adapters, home)

	require.NoError(t, err)
	t.Cleanup(func() { leave(ax) })
	queue, err := downloadqueue.Stored(t.Context(), ax)
	require.NoError(t, err)
	assert.Equal(t, downloadjob.Queue{}, queue)
	downloads, err := paths.DownloadsAt(home)
	require.NoError(t, err)
	assert.Equal(t, downloads, root)
	events, err := paths.EventsAt(home)
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(events, "downloads.db.damaged"))
}

func TestNewDownloads_FactsThatCannotBeSetAside_AreAnError(
	t *testing.T,
) {
	home := t.TempDir()
	adapters := openUnreadable(t, home)
	events, err := paths.EventsAt(home)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(events, "downloads.db.damaged", "full"), 0o750))

	_, _, err = newDownloads(adapters, home)

	assert.ErrorContains(t, err, "asynx download: adapter: set the stored downloads aside:")
}

func TestNewDownloads_AFolderThatCannotBeMade_IsAnError(
	t *testing.T,
) {
	home := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(home, nil, 0o600))

	_, _, err := newDownloads(openAdapters(t, t.TempDir()), home)

	assert.ErrorContains(t, err, "downloads path:")
}

func TestResolveDownloadsPath_WithoutAHome_IsTheOneOfTheUser(
	t *testing.T,
) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	got, err := resolveDownloadsPath("")

	require.NoError(t, err)
	want, err := paths.Downloads()
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.True(t, strings.HasPrefix(got, home), got)
}
