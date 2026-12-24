package extension_test

import (
	"slices"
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
	elsewhere := slices.DeleteFunc(domain.AllOS(), func(os domain.OS) bool { return os == domain.CurrentOS() })[0]
	refusedElsewhere := versionThatRuns("v5", crowbar, "skin", "id")
	refusedElsewhere.Targets = map[domain.OS]domain.Target{elsewhere: {}}
	testCases := []struct {
		name          string
		parents       []domain.Arrow
		extensionType string
		os            domain.OS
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
		{
			name:     "a refused version for the system asked about doesn't answer for the others",
			parents:  acceptingCrowbar(),
			os:       elsewhere,
			versions: []domain.Arrow{refusedElsewhere, fits},
		},
		{
			name:     "a version for the system asked about",
			parents:  acceptingCrowbar(),
			os:       domain.CurrentOS(),
			versions: []domain.Arrow{refusedElsewhere, fits},
			want:     []models.CatalogHit{hitOf(fits)},
		},
		{name: "a parent this machine does not know accepts nothing", versions: []domain.Arrow{fits}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			inLibrary := &library{hits: []models.CatalogHit{hitOf(tc.versions...)}}

			found, err := extension.Find(t.Context(), inLibrary, manifests{parents: tc.parents}, &index{},
				models.SearchQuery{Text: "x", OS: tc.os, Extends: crowbar, ExtensionType: tc.extensionType})

			require.NoError(t, err)
			assert.Equal(t, extension.Found{Hits: tc.want}, found)
		})
	}
}

func TestFind_Seen(
	t *testing.T,
) {
	fits, refused := versionThatRuns("v1", crowbar, "theme", "add x"), versionThatRuns("v2", crowbar, "theme", "id")
	forked := versionThatRuns("v1", "github.com/fork/crowbar", "theme", "add x")
	row := vault.IndexRow{Namespace: jira, Ref: "v1", Meta: vault.IndexMeta{Extends: crowbar, ExtensionType: "theme"}}
	installed := extension.Found{Rows: []vault.IndexRow{row}, Installed: []domain.Namespace{jira}}
	testCases := []struct {
		name      string
		parents   []domain.Arrow
		held      map[domain.Namespace]*domain.Arrow
		inLibrary []domain.Arrow
		want      extension.Found
	}{
		{name: "it fits", parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits}, want: extension.Found{Rows: []vault.IndexRow{row}}},
		{name: "it does not fit", parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &refused}},
		{name: "it extends a fork", parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &forked}},
		{name: "its manifest is gone", parents: acceptingCrowbar()},
		{name: "a parent this machine does not know accepts nothing", held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits}},
		{
			name:      "the library has a version that is refused",
			parents:   acceptingCrowbar(),
			held:      map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits},
			inLibrary: []domain.Arrow{refused},
			want:      installed,
		},
		{
			name:      "the library has a version of another type",
			parents:   acceptingCrowbar(),
			held:      map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits},
			inLibrary: []domain.Arrow{versionThatRuns("v3", crowbar, "extension", "add x")},
			want:      installed,
		},
		{
			name:      "the library has it from before it was an extension",
			parents:   acceptingCrowbar(),
			held:      map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits},
			inLibrary: []domain.Arrow{{Namespace: jira + "@v4"}},
			want:      installed,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			inLibrary := &library{versions: map[domain.Namespace][]domain.Arrow{jira: tc.inLibrary}}
			inVault := &index{rows: []vault.IndexRow{row}}

			found, err := extension.Find(t.Context(), inLibrary, manifests{parents: tc.parents, held: tc.held}, inVault,
				models.SearchQuery{Text: "x", Limit: 1, Extends: crowbar, ExtensionType: "theme"})

			require.NoError(t, err)
			assert.Equal(t, tc.want, found)
			assert.Equal(t, vault.IndexQuery{Text: "x", Limit: 500, Extends: crowbar, ExtensionType: "theme"}, inVault.asked)
			assert.Equal(t, 500, inLibrary.limit)
		})
	}
}

func TestFind_NotRead(
	t *testing.T,
) {
	fits := versionThatRuns("v1", crowbar, "theme", "add x")
	readable := manifests{parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits}}
	testCases := []struct {
		name      string
		library   *library
		manifests manifests
		index     *index
	}{
		{name: "the parent", library: &library{}, manifests: manifests{parentsErr: assert.AnError}, index: &index{}},
		{name: "the library", library: &library{hitsErr: assert.AnError}, manifests: readable, index: &index{}},
		{name: "the index", library: &library{}, manifests: readable, index: &index{err: assert.AnError}},
		{
			name:      "the versions of a seen one",
			library:   &library{versionsErr: assert.AnError},
			manifests: readable,
			index:     &index{rows: []vault.IndexRow{{Namespace: jira, Ref: "v1"}}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			found, err := extension.Find(t.Context(), tc.library, tc.manifests, tc.index, models.SearchQuery{Text: "x", Extends: crowbar})

			require.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, extension.Found{}, found)
		})
	}
}

func TestFind_Nothing(
	t *testing.T,
) {
	found, err := extension.Find(t.Context(), &library{}, manifests{parents: acceptingCrowbar()}, &index{}, models.SearchQuery{Text: "x", Extends: crowbar})

	require.NoError(t, err)
	assert.Equal(t, extension.Found{}, found)
}

func TestFind_AnotherSystem_IsJudgedByItsStepsThere(
	t *testing.T,
) {
	here := domain.CurrentOS()
	elsewhere := slices.DeleteFunc(domain.AllOS(), func(os domain.OS) bool { return os == here })[0]
	fits, refusedElsewhere := versionThatRuns("v1", crowbar, "theme", "add x"), versionThatRuns("v2", crowbar, "theme", "add x")
	fits.Targets[elsewhere] = fits.Targets[here]
	refusedElsewhere.Targets[elsewhere] = versionThatRuns("", crowbar, "theme", "id").Targets[here]
	rows := []vault.IndexRow{{Namespace: jira, Ref: "v1"}, {Namespace: jira, Ref: "v2"}}
	judged := manifests{parents: acceptingCrowbar(), held: map[domain.Namespace]*domain.Arrow{jira + "@v1": &fits, jira + "@v2": &refusedElsewhere}}
	testCases := []struct {
		name string
		os   domain.OS
		want extension.Found
	}{
		{name: "none asked for", want: extension.Found{Hits: []models.CatalogHit{hitOf(fits, refusedElsewhere)}, Rows: rows}},
		{name: "this one", os: here, want: extension.Found{Hits: []models.CatalogHit{hitOf(fits, refusedElsewhere)}, Rows: rows}},
		{name: "another one", os: elsewhere, want: extension.Found{Hits: []models.CatalogHit{hitOf(fits)}, Rows: rows[:1]}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			inLibrary := &library{hits: []models.CatalogHit{hitOf(fits, refusedElsewhere)}}

			found, err := extension.Find(t.Context(), inLibrary, judged, &index{rows: rows}, models.SearchQuery{Text: "x", OS: tc.os, Extends: crowbar})

			require.NoError(t, err)
			assert.Equal(t, tc.want, found)
		})
	}
}
