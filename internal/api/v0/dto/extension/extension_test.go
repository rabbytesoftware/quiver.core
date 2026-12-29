package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDTOFrom(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		in     domain.Extending
		parent domain.Namespace
		want   extension.DTO
	}{
		{name: "an ordinary arrow"},
		{
			name:   "an installed extension",
			in:     domain.Extending{Extends: &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}},
			parent: "github.com/char2cs/crowbar@stable",
			want:   extension.DTO{Extends: "github.com/char2cs/crowbar", ExtensionType: "theme", Parent: "github.com/char2cs/crowbar@stable"},
		},
		{
			name: "an arrow that takes extensions",
			in:   domain.Extending{Extensions: []domain.ExtensionType{{Key: "theme", Label: "Theme", Plural: "Themes"}}},
			want: extension.DTO{Accepts: []extension.TypeDTO{{Key: "theme", Label: "Theme", Plural: "Themes"}}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extension.DTOFrom(tc.in, tc.parent))
		})
	}
}
