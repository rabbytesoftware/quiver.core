package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDependencyEdge_Identity(
	t *testing.T,
) {
	const tool = domain.Namespace("github.com/acme/tool")
	testCases := []struct {
		name string
		edge domain.DependencyEdge
		want domain.Namespace
	}{
		{"nothing declared", domain.DependencyEdge{Namespace: tool}, tool},
		{"a ref", domain.DependencyEdge{Namespace: tool + "@v1"}, tool + "@v1"},
		{"a constraint", domain.DependencyEdge{Namespace: tool, Constraint: "v2.*"}, tool + "@v2.*"},
		{"a constraint and what it resolved to", domain.DependencyEdge{Namespace: tool + "@v2.3.0", Constraint: "v2.*"}, tool + "@v2.*"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.edge.Identity())
		})
	}
}

func TestDependencyEdge_Allows(
	t *testing.T,
) {
	const tool = domain.Namespace("github.com/acme/tool")
	testCases := []struct {
		name string
		edge domain.DependencyEdge
		row  domain.Namespace
		want bool
	}{
		{"any version", domain.DependencyEdge{Namespace: tool}, tool + "@v1", true},
		{"the same selector", domain.DependencyEdge{Namespace: tool + "@v2.3.0", Constraint: "v2.*"}, tool + "@v2.*", true},
		{"a commit in another case", domain.DependencyEdge{Namespace: tool + "@ABCDEF1"}, tool + "@abcdef1", true},
		{"another selector", domain.DependencyEdge{Namespace: tool + "@v2"}, tool + "@v1", false},
		{"another arrow", domain.DependencyEdge{Namespace: tool}, "github.com/acme/other@v1", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { assert.Equal(t, tc.want, tc.edge.Allows(tc.row)) })
	}
}

func TestDependencyEdge_StandsFor(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library")
	older, newer := library.WithRef("v1"), library.WithRef("v2")
	installedAt := time.Unix(1, 0)
	installed := domain.Arrow{Namespace: older, InstalledAt: installedAt}
	testCases := []struct {
		name     string
		selector string
		versions []domain.Arrow
		want     domain.Namespace
		found    bool
	}{
		{"nothing is there", "", nil, "", false},
		{"another selector", "v3", []domain.Arrow{installed}, "", false},
		{"its selector", "V1", []domain.Arrow{{Namespace: newer, InstalledAt: installedAt}, installed}, older, true},
		{"the one installed last", "", []domain.Arrow{installed, {Namespace: newer, InstalledAt: installedAt.Add(time.Hour)}}, newer, true},
		{"one a person asked for", "", []domain.Arrow{{Namespace: newer, InstalledAt: installedAt.Add(time.Hour)}, {Namespace: older, InstalledAt: installedAt, UserInstalled: true}}, older, true},
		{"one that isn't installed", "", []domain.Arrow{{Namespace: newer}, installed}, older, true},
		{"one an update brought", "", []domain.Arrow{{Namespace: newer, InstalledAt: installedAt, Brought: true}, installed}, older, true},
		{"one an update dropped", "", []domain.Arrow{{Namespace: newer, InstalledAt: installedAt, Dropped: true}, installed}, newer, true},
		{"only one an update brought", "", []domain.Arrow{{Namespace: newer, InstalledAt: installedAt, Brought: true}, {Namespace: older}}, newer, true},
		{"none is installed", "", []domain.Arrow{{Namespace: older}, {Namespace: newer}}, newer, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			meant, found := domain.DependencyEdge{Namespace: library, Constraint: tc.selector}.StandsFor(tc.versions)

			assert.Equal(t, tc.want, meant)
			assert.Equal(t, tc.found, found)
		})
	}
}
