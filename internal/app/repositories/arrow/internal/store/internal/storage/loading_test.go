package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestFindAll_RowThatCannotBeDecoded_IsLeftOut(
	t *testing.T,
) {
	const (
		whole        = domain.Namespace("github.com/user/whole@v1.0.0")
		damaged      = domain.Namespace("github.com/user/damaged@v1.0.0")
		halfReadable = domain.Namespace("github.com/user/half@v1.0.0")
		halfDamaged  = domain.Namespace("github.com/user/half@v2.0.0")
	)
	ctx := context.Background()
	db, s := newTestStoreWithDB(t)
	for _, ns := range []domain.Namespace{whole, damaged, halfReadable, halfDamaged} {
		require.NoError(t, s.SaveVersion(ctx, ns, domain.Arrow{Namespace: ns}))
	}
	corruptManifest(t, db, damaged)
	require.NoError(t, db.Exec(`UPDATE catalog_arrow_versions SET manifest = '{' WHERE namespace = ? AND ref = ?`,
		halfDamaged.BareNamespace().String(), halfDamaged.Ref()).Error)

	views, err := s.FindAll(ctx)
	require.NoError(t, err)

	readable := []domain.Namespace{}
	for _, view := range views {
		require.Len(t, view.Versions, 1)
		readable = append(readable, view.Versions[0].Namespace)
	}
	assert.Equal(t, []domain.Namespace{halfReadable, whole}, readable)
}

func TestFindRepository_FindsEveryArrowOfItAndNoOther(
	t *testing.T,
) {
	s := newTestStore(t)
	for _, ns := range []domain.Namespace{
		"github.com/u/r@stable", "github.com/u/r@nightly", "github.com/u/r/tool@v1",
		"github.com/u/r-extra@v1", "github.com/u/r.io@v1", "github.com/u/r0@v1", "github.com/u/r_@v1", "github.com/u/rr/tool@v1",
	} {
		require.NoError(t, s.SaveVersion(context.Background(), ns, domain.Arrow{Namespace: ns}))
	}

	got, err := s.FindRepository(context.Background(), "github.com/u/r")
	none, noneErr := s.FindRepository(context.Background(), "github.com/u/unknown")

	require.NoError(t, err)
	assert.Equal(t, []domain.Arrow{
		{Namespace: "github.com/u/r@nightly"}, {Namespace: "github.com/u/r@stable"}, {Namespace: "github.com/u/r/tool@v1"},
	}, got)
	require.NoError(t, noneErr)
	assert.Empty(t, none)
}

func TestFindRepository_CorruptData_Error(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/corrupt3@v1.0.0")
	require.NoError(t, s.Save(context.Background(), testViewModel(ns)))
	corruptManifest(t, db, ns)

	_, err := s.FindRepository(context.Background(), ns.GetQUID())

	require.ErrorContains(t, err, "unmarshal")
}
