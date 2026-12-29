package extensiontopic_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery/internal/extensiontopic"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestExtensionTopic(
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
		assert.Equal(t, want, extensiontopic.ExtensionTopic(parent), parent)
	}
}
