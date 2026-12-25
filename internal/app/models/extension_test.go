package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestExtensionOf(
	t *testing.T,
) {
	types := []domain.ExtensionType{{Key: "theme"}}
	extends := &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}
	testCases := []struct {
		name string
		in   domain.Arrow
		want models.Extension
	}{
		{name: "a whole arrow"},
		{name: "a parent", in: domain.Arrow{Extensions: types}, want: models.Extension{Accepts: types}},
		{name: "an extension", in: domain.Arrow{Extends: extends}, want: models.Extension{Extends: "github.com/char2cs/crowbar", ExtensionType: "theme"}},
		{
			name: "an extension that says it takes some of its own",
			in:   domain.Arrow{Extends: extends, Extensions: types},
			want: models.Extension{Extends: "github.com/char2cs/crowbar", ExtensionType: "theme"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, models.ExtensionOf(tc.in))
		})
	}
}
