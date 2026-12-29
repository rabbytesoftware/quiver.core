package switching

import (
	"maps"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type exchange struct {
	old       *domain.Arrow
	next      *domain.Arrow
	installed bool
	added     bool
}

func (e exchange) answers(
	lastRun map[string]string,
	asked map[string]string,
) map[string]string {
	defaults := make(map[string]string, len(e.old.Variables))
	for _, variable := range e.old.Variables {
		defaults[variable.Name] = variable.Default
	}
	kept := make(map[string]string, len(asked))
	for _, variable := range e.next.Variables {
		value, unset := lastRun[variable.Name], defaults[variable.Name]
		if variable.Default != "" && unset != "" && value != "" && value != unset {
			kept[variable.Name] = value
		}
	}
	maps.Copy(kept, asked)
	return kept
}
