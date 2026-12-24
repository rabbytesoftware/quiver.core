package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestAcceptedHits(
	t *testing.T,
) {
	accepting := domain.Arrow{Namespace: crowbar + "@stable", Extensions: []domain.ExtensionType{{
		Key: "theme", Rules: map[string]domain.StepRule{"install": {Run: []string{"add *"}}},
	}}}
	fits := models.CatalogHit{Namespace: "github.com/acme/fits", Metadata: *themeThatRuns(crowbar, "add x")}
	hits := []models.CatalogHit{{Namespace: "github.com/acme/refused", Metadata: *themeThatRuns(crowbar, "id")}, fits}
	testCases := []struct {
		name    string
		parents []domain.Arrow
		want    []models.CatalogHit
	}{
		{name: "the ones that fit", parents: []domain.Arrow{accepting}, want: []models.CatalogHit{fits}},
		{name: "a parent this machine does not know accepts nothing", want: []models.CatalogHit{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extension.AcceptedHits(tc.parents, hits))
		})
	}
}
