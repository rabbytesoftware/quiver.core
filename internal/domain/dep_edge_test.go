package domain_test

import (
	"testing"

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
