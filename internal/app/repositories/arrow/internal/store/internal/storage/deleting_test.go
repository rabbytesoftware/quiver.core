package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDelete(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	err := s.Save(context.Background(), testViewModel(ns))
	require.NoError(t, err)

	err = s.Delete(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestDelete_NonExistent(
	t *testing.T,
) {
	s := newTestStore(t)

	err := s.Delete(context.Background(), "github.com/nobody/pkg")
	require.NoError(t, err)
}

func TestStorage_Delete_RemovesEveryTable(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	require.NoError(t, s.Save(context.Background(), richViewModel(ns)))
	require.NoError(t, s.Delete(context.Background(), ns.BareNamespace().String()))

	for _, table := range []string{
		"catalog_arrows",
		"catalog_arrow_versions",
		"catalog_arrow_tags",
		"catalog_arrow_os",
		"catalog_arrows_fts",
	} {
		assert.Equal(t, int64(0), countRows(t, db, table), "table %s must be empty", table)
	}
}

func TestStorage_Delete_SQLFailures(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		drop    string
		wantErr string
	}{
		{name: "arrow table missing", drop: "catalog_arrows", wantErr: "delete arrow"},
		{name: "version table missing", drop: "catalog_arrow_versions", wantErr: "delete versions"},
		{name: "tag table missing", drop: "catalog_arrow_tags", wantErr: "delete tags"},
		{name: "os table missing", drop: "catalog_arrow_os", wantErr: "delete os"},
		{name: "fts table missing", drop: "catalog_arrows_fts", wantErr: "delete fts"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, s := newTestStoreWithDB(t)
			require.NoError(t, db.Exec("DROP TABLE "+tc.drop).Error)

			err := s.Delete(context.Background(), "github.com/user/chromium")
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
