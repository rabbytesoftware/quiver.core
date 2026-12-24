package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func acceptingCrowbar() []domain.Arrow {
	return []domain.Arrow{{Namespace: crowbar + "@stable", Extensions: []domain.ExtensionType{{
		Key: "theme", Rules: map[string]domain.StepRule{"install": {Run: []string{"add *"}}},
	}}}}
}

func TestFind_ExtensionAddedBeforeAParentThatRefusesIt_IsLeftOut(
	t *testing.T,
) {
	early := models.CatalogHit{Namespace: "github.com/acme/early", Metadata: *themeThatRuns(crowbar, "id")}
	fits := models.CatalogHit{Namespace: "github.com/acme/fits", Metadata: *themeThatRuns(crowbar, "add x")}
	seen := vault.IndexRow{Namespace: "github.com/acme/seen", Ref: "v1"}
	inLibrary := &library{
		parents: acceptingCrowbar(),
		hits:    []models.CatalogHit{early, fits},
		kept: kept{
			"github.com/acme/early@v2": themeThatRuns(crowbar, "add x"),
			"github.com/acme/seen@v1":  themeThatRuns(crowbar, "add x"),
		},
	}
	inVault := &index{rows: []vault.IndexRow{{Namespace: "github.com/acme/early", Ref: "v2"}, seen}}

	hits, rows, err := extension.Find(t.Context(), inLibrary, inVault, models.SearchQuery{Text: "x", Limit: 1, Extends: crowbar, ExtensionType: "theme"})

	require.NoError(t, err)
	assert.Equal(t, []models.CatalogHit{fits}, hits)
	assert.Equal(t, []vault.IndexRow{seen}, rows)
	assert.Equal(t, vault.IndexQuery{Text: "x", Limit: 500, Extends: crowbar, ExtensionType: "theme"}, inVault.asked)
	assert.Equal(t, 500, inLibrary.limit)
}

func TestFind_NotRead(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		library *library
		index   *index
	}{
		{name: "the parent", library: &library{parentsErr: assert.AnError}, index: &index{}},
		{name: "the library", library: &library{hitsErr: assert.AnError}, index: &index{}},
		{name: "the index", library: &library{}, index: &index{err: assert.AnError}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := extension.Find(t.Context(), tc.library, tc.index, models.SearchQuery{Text: "x", Extends: crowbar})

			require.ErrorIs(t, err, assert.AnError)
		})
	}
}
