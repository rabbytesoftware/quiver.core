package vault

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestFolderNames(
	t *testing.T,
) {
	tests := []struct {
		name string
		ns   domain.Namespace
		want []string
	}{
		{name: "one name", ns: stableRow, want: []string{"github.com/u/r@stable"}},
		{name: "an earlier name", ns: innerRow, want: []string{"github.com/u/r@release%2F1", "github.com/u/r@release/1"}},
		{
			name: "a name that climbs is none",
			ns:   "github.com/u/r@x/../y",
			want: []string{"github.com/u/r@x%2F..%2Fy", "github.com/u/r@x/.%2E/y"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, folderNames(tt.ns))
			assert.Equal(t, tt.want[1:], earlierFolderNames(tt.ns))
		})
	}
}
