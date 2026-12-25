package discovery

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestExtensionQuery_AsksFor(
	t *testing.T,
) {
	const crowbar = domain.Namespace("github.com/char2cs/crowbar")
	anyType, themes := ExtensionQuery{Parent: crowbar}, ExtensionQuery{Parent: crowbar, Type: "theme"}
	testCases := []struct {
		name    string
		query   ExtensionQuery
		extends *domain.Extends
		want    bool
	}{
		{name: "a whole arrow", query: anyType},
		{name: "any type", query: anyType, extends: &domain.Extends{Arrow: crowbar, Type: "extension"}, want: true},
		{name: "the type", query: themes, extends: &domain.Extends{Arrow: crowbar, Type: "theme"}, want: true},
		{name: "another type", query: themes, extends: &domain.Extends{Arrow: crowbar, Type: "extension"}},
		{name: "another parent", query: anyType, extends: &domain.Extends{Arrow: "github.com/fork/crowbar", Type: "theme"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.query.asksFor(tc.extends))
		})
	}
}
