package extensionsearch_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery/internal/extensionsearch"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestExtensionSearch_Topic(
	t *testing.T,
) {
	testCases := map[domain.Namespace]string{
		"github.com/char2cs/crowbar":                       "quiver-ext-crowbar",
		"github.com/char2cs/crowbar@stable":                "quiver-ext-crowbar",
		"github.com/acme/Quiver.Desktop":                   "quiver-ext-quiver-desktop",
		"github.com/acme/arrows/some_tool":                 "quiver-ext-some-tool",
		domain.Namespace("a/b/" + strings.Repeat("x", 60)): "quiver-ext-" + strings.Repeat("x", 39),
	}
	for parent, want := range testCases {
		assert.Equal(t, want, extensionsearch.New(parent, "", nil).Topic(), parent)
	}
}

func TestExtensionSearch_Accepts(
	t *testing.T,
) {
	const parent = domain.Namespace("github.com/char2cs/crowbar")
	versions := []domain.Arrow{{
		Namespace: parent + "@stable",
		Extending: domain.Extending{Extensions: []domain.ExtensionType{{Key: "theme"}, {Key: "addon"}}},
	}}
	extending := func(arrow domain.Namespace, kind string) domain.Arrow {
		return domain.Arrow{Namespace: "github.com/a/b@main", Extending: domain.Extending{Extends: &domain.Extends{Arrow: arrow, Type: kind}}}
	}
	testCases := []struct {
		name  string
		kind  string
		found domain.Arrow
		want  bool
	}{
		{name: "an extension it takes", found: extending(parent, "theme"), want: true},
		{name: "of the type asked for", kind: "theme", found: extending(parent, "theme"), want: true},
		{name: "of another type", kind: "addon", found: extending(parent, "theme")},
		{name: "of a type it doesn't take", found: extending(parent, "plugin")},
		{name: "of a fork", found: extending("github.com/fork/crowbar", "theme")},
		{name: "an ordinary arrow", found: domain.Arrow{Namespace: "github.com/a/b@main"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extensionsearch.New(parent, tc.kind, versions).Accepts(tc.found))
		})
	}
}
