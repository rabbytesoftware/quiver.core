package extensiontopic

import (
	"regexp"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const maxNameLength = 39

var otherLetters = regexp.MustCompile(`[^a-z0-9-]`)

func ExtensionTopic(
	parent domain.Namespace,
) string {
	bare := parent.BareNamespace().String()
	name := strings.ToLower(bare[strings.LastIndex(bare, domain.NamespaceSeparator)+1:])
	written := otherLetters.ReplaceAllString(name, "-")
	return "quiver-ext-" + written[:min(len(written), maxNameLength)]
}
