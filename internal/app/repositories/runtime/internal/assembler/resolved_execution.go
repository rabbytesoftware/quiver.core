package assembler

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type ResolvedExecution struct {
	Steps       []domainStep.Step
	Variables   map[string]string
	AvailableIn []domain.ArrowState
	WorkDir     string
	Opens       []string
	Unfilled    []UnfilledStep
}
