package redact

import (
	"slices"
	"strings"
)

const (
	replacement = "[redacted]"
	minLength   = 4
)

func Values(
	text string,
	secrets []string,
) string {
	pieces := strings.Split(strings.Join(secrets, "\n"), "\n")
	slices.SortFunc(pieces, func(a, b string) int { return len(b) - len(a) })

	replacing := make([]string, 0, 2*len(pieces))
	for _, piece := range pieces {
		piece = strings.TrimSpace(piece)
		if len(piece) >= minLength {
			replacing = append(replacing, piece, replacement)
		}
	}
	return strings.NewReplacer(replacing...).Replace(text)
}
