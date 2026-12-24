package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const (
	crowbar = domain.Namespace("github.com/char2cs/crowbar")
	jira    = domain.Namespace("github.com/acme/jira")
)

func acceptingCrowbar() []domain.Arrow {
	rules := map[string]domain.StepRule{"install": {Run: []string{"add *"}}}
	return []domain.Arrow{{
		Namespace:  crowbar + "@stable",
		Extensions: []domain.ExtensionType{{Key: "theme", Rules: rules}, {Key: "extension", Rules: rules}},
	}}
}

func versionThatRuns(
	ref string,
	parent domain.Namespace,
	extensionType string,
	command string,
) domain.Arrow {
	return domain.Arrow{
		Namespace: jira.WithRef(ref),
		Extends:   &domain.Extends{Arrow: parent, Type: extensionType},
		Targets: map[domain.OS]domain.Target{domain.CurrentOS(): {
			Lifecycle: domain.TargetLifecycle{Install: step.StepList{step.NewRunStep("", command, false, "", true)}},
		}},
	}
}

func hitOf(
	versions ...domain.Arrow,
) models.CatalogHit {
	hit := models.CatalogHit{Namespace: jira, Metadata: versions[0], Versions: versions}
	for _, version := range versions {
		hit.Refs = append(hit.Refs, version.Namespace.Ref())
	}
	return hit
}

func TestFind_InTheLibrary(
	t *testing.T,
) {
	fits, refused := versionThatRuns("v1", crowbar, "theme", "add x"), versionThatRuns("v2", crowbar, "theme", "id")
	otherType, whole := versionThatRuns("v3", crowbar, "extension", "add x"), domain.Arrow{Namespace: jira + "@v4"}
	testCases := []struct {
		name          string
		parents       []domain.Arrow
		extensionType string
		versions      []domain.Arrow
		want          []models.CatalogHit
	}{
		{name: "it fits", parents: acceptingCrowbar(), versions: []domain.Arrow{fits}, want: []models.CatalogHit{hitOf(fits)}},
		{name: "it was added before its parent, which refuses it", parents: acceptingCrowbar(), versions: []domain.Arrow{refused}},
		{name: "the first version fits", parents: acceptingCrowbar(), versions: []domain.Arrow{fits, refused}, want: []models.CatalogHit{hitOf(fits)}},
		{name: "the last version fits", parents: acceptingCrowbar(), versions: []domain.Arrow{whole, refused, fits}, want: []models.CatalogHit{hitOf(fits)}},
		{name: "two versions fit", parents: acceptingCrowbar(), versions: []domain.Arrow{otherType, refused, fits}, want: []models.CatalogHit{hitOf(otherType, fits)}},
		{
			name:          "a version of another type isn't listed",
			parents:       acceptingCrowbar(),
			extensionType: "theme",
			versions:      []domain.Arrow{whole, otherType, fits},
			want:          []models.CatalogHit{hitOf(fits)},
		},
		{name: "a parent this machine does not know accepts nothing", versions: []domain.Arrow{fits}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			inLibrary := &library{parents: tc.parents, hits: []models.CatalogHit{hitOf(tc.versions...)}}

			hits, rows, err := extension.Find(t.Context(), inLibrary, &index{},
				models.SearchQuery{Text: "x", Extends: crowbar, ExtensionType: tc.extensionType})

			require.NoError(t, err)
			assert.Equal(t, tc.want, hits)
			assert.Empty(t, rows)
		})
	}
}

func TestFind_Seen(
	t *testing.T,
) {
	fits, refused := versionThatRuns("v1", crowbar, "theme", "add x"), versionThatRuns("v2", crowbar, "theme", "id")
	forked, whole := versionThatRuns("v1", "github.com/fork/crowbar", "theme", "add x"), domain.Arrow{Namespace: jira + "@v4"}
	row := vault.IndexRow{Namespace: jira, Ref: "v1", Meta: vault.IndexMeta{Extends: crowbar, ExtensionType: "theme"}}
	testCases := []struct {
		name      string
		parents   []domain.Arrow
		held      map[domain.Namespace]*domain.Arrow
		inLibrary []domain.Arrow
		want      []vault.IndexRow
	}{
		{name: "it fits", parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits}, want: []vault.IndexRow{row}},
		{name: "it does not fit", parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &refused}},
		{name: "it extends a fork", parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &forked}},
		{name: "its manifest is gone", parents: acceptingCrowbar()},
		{name: "a parent this machine does not know accepts nothing", held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits}},
		{
			name:      "the library has it and it is refused",
			parents:   acceptingCrowbar(),
			held:      map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits},
			inLibrary: []domain.Arrow{refused},
		},
		{
			name:      "the library has a version that fits beside a refused one",
			parents:   acceptingCrowbar(),
			held:      map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits},
			inLibrary: []domain.Arrow{refused, fits},
			want:      []vault.IndexRow{row},
		},
		{
			name:      "the library has it from before it was an extension",
			parents:   acceptingCrowbar(),
			held:      map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits},
			inLibrary: []domain.Arrow{whole},
			want:      []vault.IndexRow{row},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			inLibrary := &library{parents: tc.parents, held: tc.held, versions: map[domain.Namespace][]domain.Arrow{jira: tc.inLibrary}}
			inVault := &index{rows: []vault.IndexRow{row}}

			hits, rows, err := extension.Find(t.Context(), inLibrary, inVault,
				models.SearchQuery{Text: "x", Limit: 1, Extends: crowbar, ExtensionType: "theme"})

			require.NoError(t, err)
			assert.Empty(t, hits)
			assert.Equal(t, tc.want, rows)
			assert.Equal(t, vault.IndexQuery{Text: "x", Limit: 500, Extends: crowbar, ExtensionType: "theme"}, inVault.asked)
			assert.Equal(t, 500, inLibrary.limit)
		})
	}
}

func TestFind_NotRead(
	t *testing.T,
) {
	fits := versionThatRuns("v1", crowbar, "theme", "add x")
	seen := &index{rows: []vault.IndexRow{{Namespace: jira, Ref: "v1"}}}
	testCases := []struct {
		name    string
		library *library
		index   *index
	}{
		{name: "the parent", library: &library{parentsErr: assert.AnError}, index: &index{}},
		{name: "the library", library: &library{hitsErr: assert.AnError}, index: &index{}},
		{name: "the index", library: &library{}, index: &index{err: assert.AnError}},
		{
			name: "the versions of a seen one",
			library: &library{
				parents: acceptingCrowbar(), versionsErr: assert.AnError,
				held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits},
			},
			index: seen,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := extension.Find(t.Context(), tc.library, tc.index, models.SearchQuery{Text: "x", Extends: crowbar})

			require.ErrorIs(t, err, assert.AnError)
		})
	}
}
