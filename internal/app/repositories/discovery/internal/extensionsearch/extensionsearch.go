package extensionsearch

import (
	"regexp"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

const maxNameLength = 39

var otherLetters = regexp.MustCompile(`[^a-z0-9-]`)

type ExtensionSearch interface {
	Topic() string
	Accepts(
		found domain.Arrow,
	) bool
}

type extensionSearch struct {
	parent   domain.Namespace
	kind     string
	versions []domain.Arrow
}

func New(
	parent domain.Namespace,
	kind string,
	versions []domain.Arrow,
) ExtensionSearch {
	return &extensionSearch{parent: parent, kind: kind, versions: versions}
}

func (s *extensionSearch) Topic() string {
	bare := s.parent.BareNamespace().String()
	name := strings.ToLower(bare[strings.LastIndex(bare, domain.NamespaceSeparator)+1:])
	written := otherLetters.ReplaceAllString(name, "-")
	return "quiver-ext-" + written[:min(len(written), maxNameLength)]
}

func (s *extensionSearch) Accepts(
	found domain.Arrow,
) bool {
	isOfParent := found.Extends != nil && found.Extends.Arrow == s.parent
	if !isOfParent || (s.kind != "" && found.Extends.Type != s.kind) {
		return false
	}
	found.Resolved.Ref = found.Namespace.Ref()
	return len(manifold.ExtensionFit(s.versions, s.parent, found, domain.CurrentOS())) == 0
}
