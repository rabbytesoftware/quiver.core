package confidence

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
)

type Assessment struct {
	Level           Confidence
	Warnings        []string
	Platforms       map[domain.OS]assessment.Assessment
	GeneralWarnings []string
	Picks           map[domain.OS]picker.Pick
}

// KeepsAny reports whether at least one platform survived the assessment.
func (a Assessment) KeepsAny() bool {
	return len(a.Picks) > 0
}
