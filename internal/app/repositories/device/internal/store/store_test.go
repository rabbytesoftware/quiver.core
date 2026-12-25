package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	devicestore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/device/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain/auth"
)

func newStore(
	t *testing.T,
) devicestore.Store {
	t.Helper()
	st, err := devicestore.New(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestUpsertAndGet_RoundTrips(
	t *testing.T,
) {
	st := newStore(t)

	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	d := auth.Device{
		ID: "dev-1", Label: "laptop", TokenHash: "hash-1",
		State: auth.DeviceStateActive, PairedAt: now, LastSeenAt: now,
	}

	ctx := context.Background()
	require.NoError(t, st.Upsert(ctx, d))

	got, err := st.Get(ctx, "dev-1")
	require.NoError(t, err)
	assert.Equal(t, d.ID, got.ID)
	assert.Equal(t, d.Label, got.Label)
	assert.Equal(t, d.TokenHash, got.TokenHash)
	assert.Equal(t, d.State, got.State)
	assert.True(t, d.PairedAt.Equal(got.PairedAt))
}

func TestUpsert_OverwritesExistingRow(
	t *testing.T,
) {
	st := newStore(t)

	ctx := context.Background()
	now := time.Now()
	require.NoError(t, st.Upsert(ctx, auth.Device{ID: "dev-1", TokenHash: "hash-1", State: auth.DeviceStateActive, PairedAt: now, LastSeenAt: now}))
	require.NoError(t, st.Upsert(ctx, auth.Device{ID: "dev-1", TokenHash: "hash-2", State: auth.DeviceStateActive, PairedAt: now, LastSeenAt: now}))

	got, err := st.Get(ctx, "dev-1")
	require.NoError(t, err)
	assert.Equal(t, "hash-2", got.TokenHash)

	devices, err := st.List(ctx)
	require.NoError(t, err)
	assert.Len(t, devices, 1)
}

func TestGet_Unknown_ReturnsNotFound(
	t *testing.T,
) {
	st := newStore(t)

	_, err := st.Get(context.Background(), "missing")
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestGetByTokenHash_Found(
	t *testing.T,
) {
	st := newStore(t)

	ctx := context.Background()
	now := time.Now()
	require.NoError(t, st.Upsert(ctx, auth.Device{ID: "dev-1", TokenHash: "hash-1", State: auth.DeviceStateActive, PairedAt: now, LastSeenAt: now}))

	got, err := st.GetByTokenHash(ctx, "hash-1")
	require.NoError(t, err)
	assert.Equal(t, "dev-1", got.ID)
}

func TestGetByTokenHash_Unknown_ReturnsNotFound(
	t *testing.T,
) {
	st := newStore(t)

	_, err := st.GetByTokenHash(context.Background(), "missing-hash")
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestList_ReturnsAllDevicesNewestFirst(
	t *testing.T,
) {
	st := newStore(t)

	ctx := context.Background()
	older := time.Now().Add(-time.Hour)
	newer := time.Now()
	require.NoError(t, st.Upsert(ctx, auth.Device{ID: "dev-1", TokenHash: "h1", PairedAt: older, LastSeenAt: older}))
	require.NoError(t, st.Upsert(ctx, auth.Device{ID: "dev-2", TokenHash: "h2", PairedAt: newer, LastSeenAt: newer}))

	devices, err := st.List(ctx)
	require.NoError(t, err)
	require.Len(t, devices, 2)
	assert.Equal(t, "dev-2", devices[0].ID)
}

func TestNew_NotAFile_ReturnsError(
	t *testing.T,
) {
	_, err := devicestore.New(t.TempDir())

	assert.Error(t, err)
}

func TestNew_MigrateFails_ReturnsError(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "device_store.db")
	db, err := adapterSQLite.OpenDB(path)
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE VIEW auth_devices AS SELECT 1 AS id").Error)
	require.NoError(t, adapterSQLite.CloseDB(db))

	_, err = devicestore.New(path)

	assert.ErrorContains(t, err, "device store: migrate")
}

func closedStore(
	t *testing.T,
) devicestore.Store {
	t.Helper()
	st := newStore(t)
	require.NoError(t, st.Close())
	return st
}

func TestUpsert_DBError_ReturnsWrappedError(t *testing.T) {
	st := closedStore(t)
	err := st.Upsert(context.Background(), auth.Device{ID: "dev-1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "device store: upsert")
}

func TestGet_DBError_ReturnsWrappedError(t *testing.T) {
	st := closedStore(t)
	_, err := st.Get(context.Background(), "dev-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "device store: get")
}

func TestGetByTokenHash_DBError_ReturnsWrappedError(t *testing.T) {
	st := closedStore(t)
	_, err := st.GetByTokenHash(context.Background(), "hash-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "device store: get by token hash")
}

func TestList_DBError_ReturnsWrappedError(t *testing.T) {
	st := closedStore(t)
	_, err := st.List(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "device store: list")
}
