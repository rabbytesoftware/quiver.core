package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func catalogHit(
	ns string,
	name string,
	refs ...string,
) models.CatalogHit {
	return models.CatalogHit{
		Namespace: domain.Namespace(ns),
		Metadata: domain.Arrow{
			Namespace: domain.Namespace(ns),
			ArrowMeta: domain.ArrowMeta{
				Name:        name,
				Description: name + " description",
				Tags:        []string{"tag"},
				Media:       domain.ArrowMedia{Icon: "icon.png", Banner: "banner.png"},
			},
			Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}},
		},
		Refs:       refs,
		Provenance: models.ProvenanceInstalled,
	}
}

// vaultRow mirrors the index: the namespace column is bare and the ref is its
// own column.
func vaultRow(
	ns string,
	ref string,
	name string,
	stars int,
) vault.IndexRow {
	return vault.IndexRow{
		Namespace: domain.Namespace(ns),
		Ref:       ref,
		Meta: vault.IndexMeta{
			Arrow: domain.ArrowMeta{
				Name:        name,
				Description: name + " description",
				Tags:        []string{"vault"},
				Media:       domain.ArrowMedia{Icon: "vicon.png", Banner: "vbanner.png"},
			},
			OS:     []domain.OS{domain.OSDarwinARM64},
			Stars:  stars,
			Source: "github",
		},
	}
}

func newSearch(
	hits []models.CatalogHit,
	catalogErr error,
	rows []vault.IndexRow,
	vaultErr error,
	collections []domain.Collection,
	collectionErr error,
) SearchUsecase {
	arrows := &ucmocks.MockArrow{
		SearchFn: func(_ context.Context, _ models.SearchQuery) ([]models.CatalogHit, error) {
			return hits, catalogErr
		},
	}
	v := &mocks.Vault{SearchArrowsResult: rows, SearchArrowsErr: vaultErr}
	cols := &ucmocks.MockCollection{
		ListFn: func(_ context.Context) ([]domain.Collection, error) {
			return collections, collectionErr
		},
	}
	return NewSearchUsecase(arrows, v, cols)
}

func byNamespace(
	results []models.SearchResult,
) map[domain.Namespace]models.SearchResult {
	out := make(map[domain.Namespace]models.SearchResult, len(results))
	for _, r := range results {
		out[r.Namespace] = r
	}
	return out
}

func TestSearch_EmptyQueryReturnsError(t *testing.T) {
	uc := newSearch(nil, nil, nil, nil, nil, nil)

	_, err := uc.Search(context.Background(), models.SearchQuery{Text: ""})
	require.Error(t, err)
}

func TestSearch_BlankQueryIsTreatedAsEmpty(t *testing.T) {
	uc := newSearch(nil, nil, nil, nil, nil, nil)

	_, err := uc.Search(context.Background(), models.SearchQuery{Text: "   "})
	require.Error(t, err)
}

func TestSearch_CatalogOnlyResult(
	t *testing.T,
) {
	hits := []models.CatalogHit{catalogHit("github.com/user/pkg", "pkg", "v1.0.0")}
	uc := newSearch(hits, nil, nil, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "pkg"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.Namespace("github.com/user/pkg"), got[0].Namespace)
	assert.Equal(t, "pkg", got[0].Name)
	assert.Equal(t, "pkg description", got[0].Description)
	assert.Equal(t, []string{"tag"}, got[0].Tags)
	assert.Equal(t, domain.ArrowMedia{Icon: "icon.png", Banner: "banner.png"}, got[0].Media)
	assert.Equal(t, []string{"v1.0.0"}, got[0].Versions)
	assert.Equal(t, []domain.OS{domain.OSLinuxAMD64}, got[0].CompatibleOS)
	assert.Equal(t, models.ProvenanceInstalled, got[0].Provenance)
	assert.True(t, got[0].Installed)
	assert.Nil(t, got[0].Stars)
	assert.Equal(t, domain.ArrowOriginDeclared, got[0].Origin)
	assert.Empty(t, got[0].Confidence)
}

func TestSearch_CatalogInferredArrow_CarriesOriginAndConfidence(t *testing.T) {
	hit := catalogHit("github.com/user/pkg", "pkg", "v1.0.0")
	hit.Metadata.Generator = &domain.ArrowGenerator{Name: "generator/1", Confidence: "medium"}
	uc := newSearch([]models.CatalogHit{hit}, nil, nil, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "pkg"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.ArrowOriginInferred, got[0].Origin)
	assert.Equal(t, "medium", got[0].Confidence)
}

func TestSearch_VaultOnlyResultIsMarkedSeenAndNotInstalled(
	t *testing.T,
) {
	rows := []vault.IndexRow{vaultRow("github.com/user/seen", "v2.0.0", "seen arrow", 12)}
	uc := newSearch(nil, nil, rows, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "seen"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.Namespace("github.com/user/seen"), got[0].Namespace)
	assert.Equal(t, "seen arrow", got[0].Name)
	assert.Equal(t, domain.ArrowMedia{Icon: "vicon.png", Banner: "vbanner.png"}, got[0].Media)
	assert.Equal(t, models.ProvenanceSeen, got[0].Provenance)
	assert.False(t, got[0].Installed)
	assert.Equal(t, new(12), got[0].Stars)
	assert.Equal(t, "github", got[0].Source)
	assert.Equal(t, []domain.OS{domain.OSDarwinARM64}, got[0].CompatibleOS)
	assert.Equal(t, []string{"v2.0.0"}, got[0].Versions)
	assert.Equal(t, domain.ArrowOriginDeclared, got[0].Origin)
	assert.Empty(t, got[0].Confidence)
}

func TestSearch_StarsNeverLearnedAreLeftOut(
	t *testing.T,
) {
	rows := []vault.IndexRow{vaultRow("github.com/user/seen", "v2.0.0", "seen arrow", 0)}
	uc := newSearch(nil, nil, rows, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "seen"})

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Nil(t, got[0].Stars)
}

func TestSearch_VaultInferredArrow_CarriesOriginAndConfidence(t *testing.T) {
	row := vaultRow("github.com/user/seen", "v2.0.0", "seen arrow", 12)
	row.Meta.Arrow.Generator = &domain.ArrowGenerator{Name: "generator/1", Confidence: "low"}
	uc := newSearch(nil, nil, []vault.IndexRow{row}, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "seen"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.ArrowOriginInferred, got[0].Origin)
	assert.Equal(t, "low", got[0].Confidence)
}

func TestSearch_CollisionReturnsCatalogRowOnce(
	t *testing.T,
) {
	hit := catalogHit("github.com/user/pkg", "pkg", "v1.0.0")
	hit.Metadata.Stars = new(1240)
	hits := []models.CatalogHit{hit}
	rows := []vault.IndexRow{vaultRow("github.com/user/pkg", "v9.9.9", "vault pkg", 9999)}
	uc := newSearch(hits, nil, rows, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "pkg"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "pkg", got[0].Name)
	assert.True(t, got[0].Installed)
	assert.Equal(t, []string{"v1.0.0"}, got[0].Versions, "the vault row contributes nothing")
	assert.Equal(t, new(1240), got[0].Stars)
}

func TestSearch_VaultRefsCollapseToOneResultWithAllVersions(t *testing.T) {
	rows := []vault.IndexRow{
		vaultRow("github.com/user/many", "v2.0.0", "many", 3),
		vaultRow("github.com/user/many", "v1.0.0", "many", 3),
		vaultRow("github.com/user/many", "v3.0.0", "many", 3),
	}
	uc := newSearch(nil, nil, rows, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "many"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.Namespace("github.com/user/many"), got[0].Namespace)
	assert.Equal(t, []string{"v1.0.0", "v2.0.0", "v3.0.0"}, got[0].Versions)
}

func TestSearch_FollowedCollectionMemberGetsCollectionProvenance(t *testing.T) {
	hits := []models.CatalogHit{
		catalogHit("github.com/user/member", "member", "v1.0.0"),
		catalogHit("github.com/user/stranger", "stranger", "v1.0.0"),
	}
	collections := []domain.Collection{{
		Namespace: domain.Namespace("github.com/org/list"),
		Arrows: []domain.CollectionArrow{
			{Namespace: domain.Namespace("github.com/user/member@v1.0.0")},
		},
	}}
	uc := newSearch(hits, nil, nil, nil, collections, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "thing"})
	require.NoError(t, err)
	require.Len(t, got, 2)
	indexed := byNamespace(got)
	assert.Equal(t, models.ProvenanceCollection, indexed["github.com/user/member"].Provenance)
	assert.Equal(t, models.ProvenanceInstalled, indexed["github.com/user/stranger"].Provenance)
}

func TestSearch_FollowedCollectionMemberOutranksLaterStrangers(t *testing.T) {
	hits := []models.CatalogHit{
		catalogHit("github.com/user/first", "first", "v1"),
		catalogHit("github.com/user/member", "member", "v1"),
		catalogHit("github.com/user/third", "third", "v1"),
		catalogHit("github.com/user/fourth", "fourth", "v1"),
	}
	collections := []domain.Collection{{
		Arrows: []domain.CollectionArrow{
			{Namespace: domain.Namespace("github.com/user/member@v1")},
		},
	}}
	uc := newSearch(hits, nil, nil, nil, collections, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "thing"})
	require.NoError(t, err)
	require.Len(t, got, 4)
	assert.Equal(t, domain.Namespace("github.com/user/member"), got[0].Namespace)
}

func TestSearch_NoMatchesReturnsEmptySliceNotError(t *testing.T) {
	uc := newSearch(nil, nil, nil, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "nothing"})
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestSearch_CatalogErrorPropagates(t *testing.T) {
	boom := errors.New("catalog down")
	uc := newSearch(nil, boom, nil, nil, nil, nil)

	_, err := uc.Search(context.Background(), models.SearchQuery{Text: "pkg"})
	require.ErrorIs(t, err, boom)
}

func TestSearch_VaultErrorPropagates(t *testing.T) {
	boom := errors.New("vault down")
	uc := newSearch(nil, nil, nil, boom, nil, nil)

	_, err := uc.Search(context.Background(), models.SearchQuery{Text: "pkg"})
	require.ErrorIs(t, err, boom)
}

func TestSearch_CollectionListErrorDoesNotFailTheSearch(t *testing.T) {
	hits := []models.CatalogHit{catalogHit("github.com/user/pkg", "pkg", "v1.0.0")}
	uc := newSearch(hits, nil, nil, nil, nil, errors.New("collections down"))

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "pkg"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, models.ProvenanceInstalled, got[0].Provenance)
}

func TestSearch_RespectsLimitAfterRanking(t *testing.T) {
	hits := []models.CatalogHit{
		catalogHit("github.com/user/a", "a", "v1"),
		catalogHit("github.com/user/b", "b", "v1"),
	}
	rows := []vault.IndexRow{
		vaultRow("github.com/user/c", "v1", "c", 400000),
		vaultRow("github.com/user/d", "v1", "d", 0),
	}
	uc := newSearch(hits, nil, rows, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "letter", Limit: 2})
	require.NoError(t, err)
	require.Len(t, got, 2)
	// Each set is normalised on its own, so "a" and "c" both lead their source;
	// the star boost then puts the vault row first. Truncation happens after.
	assert.Equal(t, domain.Namespace("github.com/user/c"), got[0].Namespace)
	assert.Equal(t, domain.Namespace("github.com/user/a"), got[1].Namespace)
}

func TestSearch_ExactNameMatchOutranksEarlierResult(t *testing.T) {
	hits := []models.CatalogHit{
		catalogHit("github.com/user/kafka-ui", "kafka-ui", "v1"),
		catalogHit("github.com/user/kafka", "kafka", "v1"),
		catalogHit("github.com/user/kafkacat", "kafkacat", "v1"),
	}
	uc := newSearch(hits, nil, nil, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: " kafka "})
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, domain.Namespace("github.com/user/kafka"), got[0].Namespace)
}

func TestSearch_PassesTrimmedTextAndFiltersToBothStores(t *testing.T) {
	var catalogQuery models.SearchQuery
	arrows := &ucmocks.MockArrow{
		SearchFn: func(_ context.Context, q models.SearchQuery) ([]models.CatalogHit, error) {
			catalogQuery = q
			return nil, nil
		},
	}
	v := &mocks.Vault{}
	uc := NewSearchUsecase(arrows, v, &ucmocks.MockCollection{})

	_, err := uc.Search(context.Background(), models.SearchQuery{
		Text:  "  redis  ",
		OS:    domain.OSLinuxARM64,
		Limit: 0,
	})
	require.NoError(t, err)

	assert.Equal(t, models.SearchQuery{
		Text:  "redis",
		OS:    domain.OSLinuxARM64,
		Limit: defaultSearchLimit,
	}, catalogQuery)
	assert.Equal(t, vault.IndexQuery{
		Text:  "redis",
		OS:    domain.OSLinuxARM64,
		Limit: defaultSearchLimit,
	}, v.SearchArrowsQuery)
}

// Following a collection caches its arrows into the vault without creating
// catalog rows (Follow calls Seed/ResolveManifest, never Add). A curated arrow
// you have not installed therefore arrives from the vault, so restricting the
// curation signal to catalog hits would make it dead in the case it exists for.
func TestSearch_FollowedCollectionMemberFromVaultGetsCollectionProvenance(t *testing.T) {
	rows := []vault.IndexRow{
		vaultRow("github.com/user/member@v1.0.0", "v1.0.0", "member", 0),
		vaultRow("github.com/user/stranger@v1.0.0", "v1.0.0", "stranger", 0),
	}
	collections := []domain.Collection{{
		Namespace: domain.Namespace("github.com/org/list"),
		Arrows: []domain.CollectionArrow{
			{Namespace: domain.Namespace("github.com/user/member@v1.0.0")},
		},
	}}
	uc := newSearch(nil, nil, rows, nil, collections, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "thing"})
	require.NoError(t, err)
	require.Len(t, got, 2)

	indexed := byNamespace(got)
	assert.Equal(t, models.ProvenanceCollection, indexed["github.com/user/member"].Provenance)
	assert.Equal(t, models.ProvenanceSeen, indexed["github.com/user/stranger"].Provenance)
	assert.False(t, indexed["github.com/user/member"].Installed,
		"a curated arrow you have not installed is still not installed")
}

// Mirrors TestSearch_FollowedCollectionMemberOutranksLaterStrangers on the vault
// side. Four rows, not two: base scores span [0,1] across the set, so with only
// two results a 0.5 boost cannot close a full-range gap. That is a property of
// the weights, not a bug — the boost is meant to reorder near-equal relevance,
// not to override it.
func TestSearch_FollowedVaultMemberOutranksLaterStranger(t *testing.T) {
	rows := []vault.IndexRow{
		vaultRow("github.com/user/first@v1", "v1", "first", 0),
		vaultRow("github.com/user/member@v1", "v1", "member", 0),
		vaultRow("github.com/user/third@v1", "v1", "third", 0),
		vaultRow("github.com/user/fourth@v1", "v1", "fourth", 0),
	}
	collections := []domain.Collection{{
		Arrows: []domain.CollectionArrow{
			{Namespace: domain.Namespace("github.com/user/member@v1")},
		},
	}}
	uc := newSearch(nil, nil, rows, nil, collections, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "thing"})
	require.NoError(t, err)
	require.Len(t, got, 4)
	assert.Equal(t, domain.Namespace("github.com/user/member"), got[0].Namespace,
		"the curation boost must apply to vault results, not only catalog ones")
}

func TestSearch_VaultLaneRequestIsWidenedByCatalogHits(t *testing.T) {
	arrows := &ucmocks.MockArrow{
		SearchFn: func(_ context.Context, _ models.SearchQuery) ([]models.CatalogHit, error) {
			return []models.CatalogHit{
				catalogHit("github.com/u/a", "a", "v1"),
				catalogHit("github.com/u/b", "b", "v1"),
			}, nil
		},
	}
	v := &mocks.Vault{}
	uc := NewSearchUsecase(arrows, v, &ucmocks.MockCollection{})

	_, err := uc.Search(context.Background(), models.SearchQuery{Text: "x", Limit: 5})
	require.NoError(t, err)

	assert.Equal(t, 7, v.SearchArrowsQuery.Limit)
}

func TestSearch_SaysTheConfidenceOnThisMachine(
	t *testing.T,
) {
	generator := &domain.ArrowGenerator{
		Name:       "fletcher/1",
		Confidence: "medium",
		Platforms:  map[domain.OS]assessment.Assessment{domain.CurrentOS(): {Confidence: "high"}},
	}
	hit := catalogHit("github.com/user/pkg", "pkg", "v1.0.0")
	hit.Metadata.Generator = generator
	row := vaultRow("github.com/user/seen", "v2.0.0", "seen pkg", 12)
	row.Meta.Arrow.Generator = generator
	uc := newSearch([]models.CatalogHit{hit}, nil, []vault.IndexRow{row}, nil, nil, nil)

	got, err := uc.Search(context.Background(), models.SearchQuery{Text: "pkg"})

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "high", got[0].HostConfidence)
	assert.Equal(t, "high", got[1].HostConfidence)
}

func TestSearch_Extensions(
	t *testing.T,
) {
	const crowbar, dark = domain.Namespace("github.com/char2cs/crowbar"), domain.Namespace("github.com/acme/dark")
	theme := domain.Arrow{Extends: &domain.Extends{Arrow: crowbar, Type: "theme"}}
	jira, row := catalogHit("github.com/acme/jira", "jira", "v1"), vaultRow(dark.String(), "v2", "dark", 1)
	jira.Metadata.Extends, jira.Versions = theme.Extends, []domain.Arrow{theme}
	row.Meta.Extends, row.Meta.ExtensionType = crowbar, "theme"
	parent := []domain.Arrow{{Namespace: crowbar + "@stable", Extensions: []domain.ExtensionType{{Key: "theme"}}}}
	arrows := &ucmocks.MockArrow{SearchFn: func(context.Context, models.SearchQuery) ([]models.CatalogHit, error) {
		return []models.CatalogHit{jira}, nil
	}}
	arrows.ParentVersionsFn = func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return parent, nil }
	arrows.HeldManifestFn = func(context.Context, domain.Namespace) (*domain.Arrow, bool) { return &theme, true }
	arrows.VersionsFn = func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return []domain.Arrow{{}}, nil }
	uc := NewSearchUsecase(arrows, &mocks.Vault{SearchArrowsResult: []vault.IndexRow{row}}, &ucmocks.MockCollection{})

	got, err := uc.Search(t.Context(), models.SearchQuery{Text: " x ", Extends: crowbar, ExtensionType: "theme"})

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, models.Extension{Extends: crowbar, ExtensionType: "theme"}, got[0].Extension)
	seen := byNamespace(got)[dark]
	assert.True(t, seen.Installed, "the library holds another version of it")
	assert.Empty(t, seen.Provenance)
	_, err = uc.Search(t.Context(), models.SearchQuery{Text: " ", Extends: crowbar})
	require.ErrorIs(t, err, apperrors.ErrSearchWordsRequired)
}
