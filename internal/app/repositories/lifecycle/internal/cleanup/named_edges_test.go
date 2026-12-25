package cleanup

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestNames(
	t *testing.T,
) {
	edge := []domain.DependencyEdge{{Namespace: older}}
	testCases := []struct {
		name   string
		target domain.Target
		want   bool
	}{
		{"a tool", domain.Target{Tools: edge}, true},
		{"a service", domain.Target{Services: edge}, true},
		{"something else", domain.Target{Tools: []domain.DependencyEdge{{Namespace: app}}}, false},
		{"nothing", domain.Target{}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, names(tc.target, library))
		})
	}
}
