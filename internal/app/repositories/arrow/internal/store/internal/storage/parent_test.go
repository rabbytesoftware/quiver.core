package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestSave_CorruptStoredManifest_RefreshParentError(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/corrupt3@v1.0.0")

	require.NoError(t, s.Save(context.Background(), richViewModel(ns)))
	corruptManifest(t, db, ns)

	other := ns.WithRef("v2.0.0")
	err := s.SaveVersion(context.Background(), other, domain.Arrow{Namespace: other})
	require.ErrorContains(t, err, "unmarshal")
}

func TestStorage_Save_ProvenanceInstalledWhenUserInstalled(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	vm := richViewModel(ns)
	vm.Versions[0].Metadata.UserInstalled = true

	require.NoError(t, s.Save(context.Background(), vm))

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, storage.ProvenanceInstalled, found.Provenance)
}

func TestStorage_Save_ProvenanceDependencyOtherwise(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	require.NoError(t, s.Save(context.Background(), richViewModel(ns)))

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, storage.ProvenanceDependency, found.Provenance)
}

func TestStorage_Save_UpdatesTagsAndOSOnResave(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	require.NoError(t, s.Save(context.Background(), richViewModel(ns)))

	next := richViewModel(ns)
	next.Versions[0].Metadata.Tags = []string{"editor"}
	next.Versions[0].Metadata.Targets = map[domain.OS]domain.Target{domain.OSWindowsAMD64: {}}
	require.NoError(t, s.Save(context.Background(), next))

	var tags []string
	require.NoError(t, db.Raw(`SELECT tag FROM catalog_arrow_tags`).Scan(&tags).Error)
	assert.Equal(t, []string{"editor"}, tags)

	var oses []string
	require.NoError(t, db.Raw(`SELECT os FROM catalog_arrow_os`).Scan(&oses).Error)
	assert.Equal(t, []string{"windows/amd64"}, oses)
}

func TestStorage_Save_NoVersionsStillCreatesParent(
	t *testing.T,
) {
	s := newTestStore(t)
	bare := domain.Namespace("github.com/user/empty")

	require.NoError(t, s.Save(context.Background(), storage.ViewModel{Namespace: bare}))

	found, err := s.FindByKey(context.Background(), bare.String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Empty(t, found.Versions)
	assert.Equal(t, domain.Arrow{}, found.Metadata)
}

func TestStorage_Save_RefreshParentLoadError(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	require.NoError(t, db.Exec(`DROP TABLE catalog_arrow_versions`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE catalog_arrow_versions (namespace TEXT)`).Error)

	err := s.Save(context.Background(), storage.ViewModel{
		Namespace: domain.Namespace("github.com/user/chromium"),
	})
	require.ErrorContains(t, err, "load versions")
}

func TestStorage_Save_DuplicateTagsWrittenOnce(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	vm := richViewModel(ns)
	vm.Versions[0].Metadata.Tags = []string{"browser", "browser", "web"}
	require.NoError(t, s.Save(context.Background(), vm))

	var tags []string
	require.NoError(t, db.Raw(`SELECT tag FROM catalog_arrow_tags ORDER BY tag`).Scan(&tags).Error)
	assert.Equal(t, []string{"browser", "web"}, tags)
}
