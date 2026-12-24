package runtime

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type ResolvedExecution struct {
	Steps       []step.Step
	Variables   map[string]string
	AvailableIn []domain.ArrowState
	WorkDir     string
	Opens       []string
	Unfilled    []UnfilledStep
}
