package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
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
	kept, err := filepath.Glob(filepath.Join(events, "downloads.db.damaged-*"))
	require.NoError(t, err)
	assert.Len(t, kept, 1)
}

type refusingStore struct {
	sqlite.Store
}

func (refusingStore) ReadFrom(
	context.Context,
	string,
	int64,
) ([][]byte, error) {
	return nil, sqlite.ErrRead
}

func TestNewDownloads_AStoreThatDoesNotAnswer_KeepsItsFiles(
	t *testing.T,
) {
	home := t.TempDir()
	adapters := openUnreadable(t, home)
	adapters.Download.Events = refusingStore{Store: adapters.Download.Events}
	events, err := paths.EventsAt(home)
	require.NoError(t, err)

	_, _, err = newDownloads(adapters, home)

	require.ErrorIs(t, err, sqlite.ErrRead)
	kept, err := filepath.Glob(filepath.Join(events, "*.damaged-*"))
	require.NoError(t, err)
	assert.Empty(t, kept)
	assert.FileExists(t, filepath.Join(events, "downloads.db"))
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
