package usecases

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const extendedArrow = domain.Namespace("github.com/char2cs/crowbar")

func themeRow(
	ns string,
) vault.IndexRow {
	row := vaultRow(ns, "v1", "jira", 1)
	row.Meta.Extends, row.Meta.ExtensionType = extendedArrow, "theme"
	return row
}

func themeThatRuns(
	parent domain.Namespace,
	command string,
) *domain.Arrow {
	return &domain.Arrow{
		Extends: &domain.Extends{Arrow: parent, Type: "theme"},
		Targets: map[domain.OS]domain.Target{domain.CurrentOS(): {
			Lifecycle: domain.TargetLifecycle{Install: step.StepList{step.NewRunStep("", command, false, "", true)}},
		}},
	}
}

func extensionSearch(
	index *mocks.Vault,
	parents []domain.Arrow,
	parentsErr error,
) SearchUsecase {
	installed := catalogHit("github.com/acme/installed", "jira", "v1")
	installed.Metadata.Extends = &domain.Extends{Arrow: extendedArrow, Type: "theme"}
	arrows := &ucmocks.MockArrow{SearchFn: func(context.Context, models.SearchQuery) ([]models.CatalogHit, error) {
		return []models.CatalogHit{installed}, nil
	}}
	arrows.ParentVersionsFn = func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return parents, parentsErr }
	held := map[domain.Namespace]*domain.Arrow{
		"github.com/acme/fits@v1":    themeThatRuns(extendedArrow, "add x"),
		"github.com/acme/refused@v1": themeThatRuns(extendedArrow, "id"),
	}
	arrows.HeldManifestFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, bool) {
		return held[ns], held[ns] != nil
	}
	return NewSearchUsecase(arrows, index, &ucmocks.MockCollection{})
}

func TestSearch_Extensions(
	t *testing.T,
) {
	accepting := domain.Arrow{Namespace: extendedArrow + "@stable", Extensions: []domain.ExtensionType{{
		Key: "theme", Rules: map[string]domain.StepRule{"install": {Run: []string{"add *"}}},
	}}}
	testCases := []struct {
		name    string
		parents []domain.Arrow
		limit   int
		want    []domain.Namespace
	}{
		{name: "what is installed, and what was seen and fits", parents: []domain.Arrow{accepting}, limit: 10, want: []domain.Namespace{"github.com/acme/fits", "github.com/acme/installed"}},
		{name: "no more than asked for", parents: []domain.Arrow{accepting}, limit: 1, want: []domain.Namespace{"github.com/acme/fits"}},
		{name: "a parent this machine does not know accepts nothing", limit: 10, want: []domain.Namespace{"github.com/acme/installed"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			index := &mocks.Vault{SearchArrowsResult: []vault.IndexRow{
				themeRow("github.com/acme/refused"), themeRow("github.com/acme/fits"), themeRow("github.com/acme/evicted"),
			}}
			uc := extensionSearch(index, tc.parents, nil)

			got, err := uc.Search(t.Context(), models.SearchQuery{Text: " jira ", Limit: tc.limit, Extends: extendedArrow, ExtensionType: "theme"})

			require.NoError(t, err)
			var found []domain.Namespace
			for _, result := range got {
				found = append(found, result.Namespace)
				assert.Equal(t, models.Extension{Extends: extendedArrow, ExtensionType: "theme"}, result.Extension)
			}
			assert.Equal(t, tc.want, found)
			assert.Equal(t, vault.IndexQuery{Text: "jira", Limit: extensionsReadAtMost, Extends: extendedArrow, ExtensionType: "theme"}, index.SearchArrowsQuery)
		})
	}
}

func TestSearch_Extensions_Refused(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		query      models.SearchQuery
		indexErr   error
		parentsErr error
		want       error
	}{
		{name: "no words", query: models.SearchQuery{Text: " ", Extends: extendedArrow}, want: apperrors.ErrSearchWordsRequired},
		{name: "no namespace", query: models.SearchQuery{Text: "jira", Extends: "crowbar"}, want: apperrors.ErrInvalidNamespace},
		{name: "the index cannot be read", query: models.SearchQuery{Text: "jira", Extends: extendedArrow}, indexErr: assert.AnError, want: assert.AnError},
		{name: "the parent cannot be read", query: models.SearchQuery{Text: "jira", Extends: extendedArrow}, parentsErr: assert.AnError, want: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			uc := extensionSearch(&mocks.Vault{SearchArrowsErr: tc.indexErr}, nil, tc.parentsErr)

			_, err := uc.Search(t.Context(), tc.query)

			require.ErrorIs(t, err, tc.want)
		})
	}
}
