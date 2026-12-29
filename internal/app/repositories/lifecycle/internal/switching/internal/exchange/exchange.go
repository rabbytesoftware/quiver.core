package exchange

import (
	"maps"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func Answers(
	old *domain.Arrow,
	next *domain.Arrow,
	lastRun map[string]string,
	asked map[string]string,
) map[string]string {
	defaults := make(map[string]string, len(old.Variables))
	for _, variable := range old.Variables {
		defaults[variable.Name] = variable.Default
	}
	kept := make(map[string]string, len(asked))
	for _, variable := range next.Variables {
		value, unset := lastRun[variable.Name], defaults[variable.Name]
		if variable.Default != "" && unset != "" && value != "" && value != unset {
			kept[variable.Name] = value
		}
	}
	maps.Copy(kept, asked)
	return kept
}
