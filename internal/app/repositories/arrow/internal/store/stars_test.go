package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestKnownStars(
	t *testing.T,
) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	testCases := []struct {
		name          string
		rows          []domain.Arrow
		vault         vault.Vault
		wantStars     *int
		wantCheckedAt time.Time
	}{
		{name: "never learned", vault: &mocks.Vault{}},
		{name: "no index"},
		{name: "a search found it", vault: &mocks.Vault{FindStarsResult: new(42)}, wantStars: new(42)},
		{name: "the index can't be read", vault: &mocks.Vault{FindStarsResult: new(42), FindStarsErr: errors.New("closed")}},
		{
			name: "another row of the repository, the one checked last",
			rows: []domain.Arrow{
				{Namespace: "github.com/u/r@stable", Stars: new(100), StarsCheckedAt: now.Add(-2 * time.Hour)},
				{Namespace: "github.com/u/r@nightly", Stars: new(120), StarsCheckedAt: now.Add(-time.Hour)},
			},
			vault:         &mocks.Vault{FindStarsResult: new(42)},
			wantStars:     new(120),
			wantCheckedAt: now.Add(-time.Hour),
		},
		{
			name:      "a fork's row doesn't count",
			rows:      []domain.Arrow{{Namespace: "github.com/fork/r@stable", Stars: new(7), StarsCheckedAt: now}},
			vault:     &mocks.Vault{FindStarsResult: new(42)},
			wantStars: new(42),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			s := storeHolding(t, tc.vault, tc.rows)

			stars, checkedAt := s.KnownStars(context.Background(), "github.com/u/r@v9")

			assert.Equal(t, tc.wantStars, stars)
			assert.True(t, tc.wantCheckedAt.Equal(checkedAt), checkedAt)
		})
	}
}

func storeHolding(
	t *testing.T,
	v vault.Vault,
	rows []domain.Arrow,
) store.Store {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	s, err := store.New(db, v, &mocks.Manifold{})
	require.NoError(t, err)
	for _, row := range rows {
		require.NoError(t, s.Project(context.Background(), row))
	}
	return s
}

func TestKnownStars_RowsThatCannotBeRead_LeaveWhatASearchFound(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	s, err := store.New(db, &mocks.Vault{FindStarsResult: new(42)}, &mocks.Manifold{})
	require.NoError(t, err)
	require.NoError(t, adapterSQLite.CloseDB(db))

	stars, checkedAt := s.KnownStars(context.Background(), "github.com/u/r@v9")

	assert.Equal(t, new(42), stars)
	assert.True(t, checkedAt.IsZero())
}
