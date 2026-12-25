package store_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestSearch_MatchesSeededArrow(
	t *testing.T,
) {
	r := newTestReader(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	seedArrow(t, r, domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "Searchable Pkg"},
	})

	got, err := r.Search(context.Background(), models.SearchQuery{Text: "Searchable"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, ns.BareNamespace(), got[0].Namespace)
	assert.Equal(t, "Searchable Pkg", got[0].Metadata.Name)
	assert.Equal(t, []string{"v1.0.0"}, got[0].Refs)
	assert.Equal(t, models.ProvenanceDependency, got[0].Provenance)
}

func TestSearch_NoMatchReturnsEmpty(
	t *testing.T,
) {
	r := newTestReader(t)
	seedArrow(t, r, domain.Arrow{
		Namespace: domain.Namespace("github.com/user/pkg@v1.0.0"),
		ArrowMeta: domain.ArrowMeta{Name: "Searchable Pkg"},
	})

	got, err := r.Search(context.Background(), models.SearchQuery{Text: "absent"})
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestSearch_DBError(
	t *testing.T,
) {
	r, db := newTestReaderWithRawDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = r.Search(context.Background(), models.SearchQuery{Text: "anything"})
	require.Error(t, err)
}
