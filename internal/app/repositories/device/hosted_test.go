package device_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/device"
	"github.com/rabbytesoftware/quiver.core/internal/domain/auth"
)

func hostedDeviceAsynx(
	t *testing.T,
) bind.Bound[auth.Device] {
	t.Helper()
	dir := t.TempDir()
	es, err := sqlite.NewEventStore(filepath.Join(dir, "device.db"))
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(filepath.Join(dir, "device_snapshots.db"))
	require.NoError(t, err)
	ax, err := bind.Build(asynx.New[auth.Device]().
		WithEventStore(es).WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 2, QueueDepth: 100}), es, ss)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = ax.Shutdown(context.Background())
		_ = es.Close()
		_ = ss.Close()
	})
	return ax
}

func TestHostedDevice_ReadModelCommitsWithTheEvent(
	t *testing.T,
) {
	ax := hostedDeviceAsynx(t)
	repo, err := device.NewFromDBPath(ax, "")
	require.NoError(t, err)
	ax.Ready()
	ctx := context.Background()

	require.NoError(t, repo.Pair(ctx, "dev-1", "laptop", "hash-1"))
	got, err := repo.Authenticate(ctx, "hash-1")
	require.NoError(t, err)
	assert.Equal(t, "dev-1", got.ID)

	require.NoError(t, repo.Revoke(ctx, "dev-1"))
	_, err = repo.Authenticate(ctx, "hash-1")
	require.Error(t, err, "a revoked device authenticates nothing the moment Revoke returns")
}

func deviceStoreOfTheLastRelease(
	t *testing.T,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "device_store.db")
	db, err := adapterSQLite.OpenDB(path)
	require.NoError(t, err)
	for _, statement := range []string{
		"CREATE TABLE `auth_devices` (`id` text,`label` text,`token_hash` text,`state` text,`paired_at` integer,`last_seen_at` integer,PRIMARY KEY (`id`))",
		"CREATE UNIQUE INDEX `idx_auth_devices_token_hash` ON `auth_devices`(`token_hash`)",
		"INSERT INTO auth_devices VALUES ('dev-old', 'phone', 'hash-old', 'active', 1, 2)",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}
	require.NoError(t, adapterSQLite.CloseDB(db))
	return path
}

func TestHostedDevice_PairedWithAnEarlierRelease(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		isTaken    bool
		wantBeside bool
	}{
		{name: "the file is set aside"},
		{name: "a file that can't be renamed stays", isTaken: true, wantBeside: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			path := deviceStoreOfTheLastRelease(t)
			require.NoError(t, os.MkdirAll(asideOf(path, tc.isTaken), 0o750))
			ax := hostedDeviceAsynx(t)
			repo, err := device.NewFromDBPath(ax, path)
			require.NoError(t, err)
			ax.Ready()

			got, err := repo.Authenticate(context.Background(), "hash-old")

			require.NoError(t, err)
			assert.Equal(t, "dev-old", got.ID)
			assert.Equal(t, tc.wantBeside, isThere(path))
		})
	}
}

func asideOf(
	path string,
	isTaken bool,
) string {
	if isTaken {
		return filepath.Join(path+".migrated", "taken")
	}
	return filepath.Dir(path)
}

func isThere(
	path string,
) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestHostedDevice_ASecondStart_TakesNothingOverAgain(
	t *testing.T,
) {
	path := deviceStoreOfTheLastRelease(t)
	require.NoError(t, os.MkdirAll(asideOf(path, true), 0o750))
	ctx, ax := context.Background(), hostedDeviceAsynx(t)
	repo, err := device.NewFromDBPath(ax, path)
	require.NoError(t, err)
	ax.Ready()
	require.NoError(t, repo.Pair(ctx, "dev-old", "phone", "hash-new"))

	again, err := device.NewFromDBPath(ax, path)

	require.NoError(t, err)
	_, oldErr := again.Authenticate(ctx, "hash-old")
	got, err := again.Authenticate(ctx, "hash-new")
	require.ErrorIs(t, oldErr, apperrors.ErrUnauthorized)
	require.NoError(t, err)
	assert.Equal(t, "dev-old", got.ID)
}

func TestHostedDevice_AFileThatIsNoDatabase_IsAnError(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "device_store.db")
	require.NoError(t, os.WriteFile(path, []byte("this is not a database, but it is long enough to be read"), 0o600))

	_, err := device.NewFromDBPath(hostedDeviceAsynx(t), path)

	require.ErrorContains(t, err, "import legacy rows")
	assert.FileExists(t, path)
}
