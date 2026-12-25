package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestTarget_Needs(
	t *testing.T,
) {
	const tool = domain.Namespace("github.com/acme/tool@v1")
	edges := []domain.DependencyEdge{{Namespace: tool}}
	testCases := []struct {
		name   string
		target domain.Target
		want   bool
	}{
		{"a tool", domain.Target{Tools: edges}, true},
		{"a service", domain.Target{Services: edges}, true},
		{"another selector", domain.Target{Tools: []domain.DependencyEdge{{Namespace: "github.com/acme/tool@v2"}}}, false},
		{"nothing", domain.Target{}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { assert.Equal(t, tc.want, tc.target.Needs(tool)) })
	}
}
