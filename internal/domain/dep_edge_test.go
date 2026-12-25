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

func TestDependencyEdge_Means(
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
		t.Run(tc.name, func(t *testing.T) { assert.Equal(t, tc.want, tc.edge.Means(tc.row)) })
	}
}

func row(
	selector string,
	installed time.Time,
	dropped bool,
) domain.Arrow {
	return domain.Arrow{Namespace: domain.Namespace("github.com/acme/library").WithRef(selector), InstalledAt: installed, Dropped: dropped}
}

func TestDependencyEdge_Meant(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library")
	first, second := time.Unix(1, 0), time.Unix(2, 0)
	testCases := []struct {
		name     string
		selector string
		versions []domain.Arrow
		want     domain.Namespace
		found    bool
	}{
		{"nothing is there", "", nil, "", false},
		{"another selector", "v3", []domain.Arrow{row("v1", first, false)}, "", false},
		{"its selector", "V1", []domain.Arrow{row("v2", second, false), row("v1", first, true)}, library.WithRef("v1"), true},
		{"the one that isn't marked", "", []domain.Arrow{row("v2", second, true), row("v1", first, false)}, library.WithRef("v1"), true},
		{"the first of two that aren't", "", []domain.Arrow{row("v2", second, false), row("v1", first, false)}, library.WithRef("v2"), true},
		{"the oldest of two that are", "", []domain.Arrow{row("v2", second, true), row("v1", first, true)}, library.WithRef("v1"), true},
		{"one that is installed", "", []domain.Arrow{row("v2", time.Time{}, false), row("v1", first, true)}, library.WithRef("v1"), true},
		{"none is installed", "", []domain.Arrow{row("v2", time.Time{}, false), row("v1", time.Time{}, false)}, library.WithRef("v2"), true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			meant, found := domain.DependencyEdge{Namespace: library, Constraint: tc.selector}.Meant(tc.versions)

			assert.Equal(t, tc.want, meant)
			assert.Equal(t, tc.found, found)
		})
	}
}
