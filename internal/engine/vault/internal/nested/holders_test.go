package nested_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
)

func TestHolders(
	t *testing.T,
) {
	tests := []struct {
		folder string
		want   []string
	}{
		{folder: "h/u/r@release/1/2", want: []string{"h/u/r@release", "h/u/r@release/1"}},
		{folder: "h/u/r@release", want: []string{}},
		{folder: "h/u/group/r@release", want: []string{}},
		{folder: "", want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.folder, func(t *testing.T) {
			assert.Equal(t, tt.want, nested.Holders(tt.folder))
		})
	}
}
