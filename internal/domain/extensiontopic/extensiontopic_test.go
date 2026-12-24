package extensiontopic_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensiontopic"
)

func TestExtensionTopic(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		parent domain.Namespace
		want   string
	}{
		{name: "a repository", parent: "github.com/char2cs/crowbar", want: "quiver-ext-crowbar"},
		{name: "a version is left out", parent: "github.com/char2cs/crowbar@release/v1", want: "quiver-ext-crowbar"},
		{name: "an arrow of a collection", parent: "github.com/char2cs/tools/crowbar", want: "quiver-ext-crowbar"},
		{name: "upper case", parent: "github.com/char2cs/CrowBar", want: "quiver-ext-crowbar"},
		{name: "dots and underscores", parent: "github.com/rabbytesoftware/quiver.core_2", want: "quiver-ext-quiver-core-2"},
		{name: "a letter outside the alphabet", parent: "github.com/acme/caña", want: "quiver-ext-ca-a"},
		{
			name:   "a long name is cut at 39 characters",
			parent: "github.com/acme/abcdefghijklmnopqrstuvwxyz0123456789abcdef",
			want:   "quiver-ext-abcdefghijklmnopqrstuvwxyz0123456789abc",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extensiontopic.ExtensionTopic(tc.parent))
		})
	}
}
