package extensiontopic

import (
	"strings"
	"unicode"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	prefix        = "quiver-ext-"
	maxNameLength = 39
	kept          = "abcdefghijklmnopqrstuvwxyz0123456789-"
)

func ExtensionTopic(
	parent domain.Namespace,
) string {
	bare := parent.BareNamespace().String()
	name := bare[strings.LastIndex(bare, domain.NamespaceSeparator)+1:]
	written := strings.Map(topicLetter, name)
	return prefix + written[:min(len(written), maxNameLength)]
}

func topicLetter(
	letter rune,
) rune {
	lower := unicode.ToLower(letter)
	if strings.ContainsRune(kept, lower) {
		return lower
	}
	return '-'
}
