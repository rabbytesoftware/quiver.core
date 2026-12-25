package versionclaim_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/versionclaim"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const ns = domain.Namespace("github.com/user/pkg@v1.0.0")

func now() time.Time {
	return time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
}

func TestVersionClaim_Claim(
	t *testing.T,
) {
	testCases := []struct {
		name          string
		seeded        []domain.Namespace
		lastCheckedAt time.Time
		want          bool
	}{
		{name: "a row never checked", seeded: []domain.Namespace{ns}, want: true},
		{name: "a row checked within the TTL", seeded: []domain.Namespace{ns}, lastCheckedAt: now().Add(-59 * time.Minute)},
		{name: "a row checked a TTL ago", seeded: []domain.Namespace{ns}, lastCheckedAt: now().Add(-time.Hour), want: true},
		{name: "a namespace without a row"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStorage(t)
			seed(t, db, tc.seeded...)

			got, err := versionclaim.New(db, now).Claim(context.Background(), ns, tc.lastCheckedAt)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestVersionClaim_Claim_SecondClaimLoses(
	t *testing.T,
) {
	db := openStorage(t)
	seed(t, db, ns)
	claims := versionclaim.New(db, now)

	first, err := claims.Claim(context.Background(), ns, time.Time{})
	require.NoError(t, err)
	second, err := claims.Claim(context.Background(), ns, time.Time{})
	require.NoError(t, err)

	assert.True(t, first)
	assert.False(t, second, "both readers saw a stale row, and only one may check it")
}

func TestVersionClaim_Claim_WithinTheTTL_NeverTouchesTheDatabase(
	t *testing.T,
) {
	claims := versionclaim.New(closedStorage(t), now)

	needs, err := claims.Claim(context.Background(), ns, now().Add(-time.Minute))

	require.NoError(t, err)
	assert.False(t, needs)
}

func TestVersionClaim_Claim_StorageFails_ReturnsTheError(
	t *testing.T,
) {
	_, err := versionclaim.New(closedStorage(t), now).Claim(context.Background(), ns, time.Time{})

	require.Error(t, err)
}

func openStorage(
	t *testing.T,
) storage.Store {
	t.Helper()
	conn, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapterSQLite.CloseDB(conn) })
	db, err := storage.New(conn)
	require.NoError(t, err)
	return db
}

func closedStorage(
	t *testing.T,
) storage.Store {
	t.Helper()
	conn, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	db, err := storage.New(conn)
	require.NoError(t, err)
	require.NoError(t, adapterSQLite.CloseDB(conn))
	return db
}

func seed(
	t *testing.T,
	db storage.Store,
	namespaces ...domain.Namespace,
) {
	t.Helper()
	for _, seeded := range namespaces {
		require.NoError(t, db.SaveVersion(context.Background(), seeded, domain.Arrow{Namespace: seeded}))
	}
}
