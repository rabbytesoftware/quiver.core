//go:build integration

package kit

import (
	"path/filepath"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/require"

	eventstore "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

func SpoilRuntime(
	t *testing.T,
	home string,
	ns string,
) {
	t.Helper()
	folder, err := paths.EventsAt(home)
	require.NoError(t, err)
	snapshots, err := eventstore.NewSnapshotStore(filepath.Join(folder, "runtime_snapshots.db"))
	require.NoError(t, err)
	require.NoError(t, snapshots.Delete(t.Context(), ns))
	require.NoError(t, snapshots.Close())
	events, err := eventstore.NewEventStore(filepath.Join(folder, "runtime.db"))
	require.NoError(t, err)
	require.NoError(t, events.Atomically(t.Context(), func(
		tx asynxModels.Tx,
	) error {
		require.NoError(t, tx.DeleteStream(t.Context(), "events:"+ns))
		return tx.Append(t.Context(), "events:"+ns, 1, []byte("not a fact"))
	}))
	require.NoError(t, events.Close())
}
