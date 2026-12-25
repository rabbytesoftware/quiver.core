package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MarkNeeded struct {
	Namespace domain.Namespace
}

func (c MarkNeeded) AggregateID() string {
	return c.Namespace.String()
}

func (c MarkNeeded) EventName() string {
	return "arrow.needed." + c.Namespace.String()
}

func (c MarkNeeded) ShouldSnapshot() bool {
	return true
}

func (c MarkNeeded) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("mark needed: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c MarkNeeded) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.Dropped, next.Brought = false, false
	return next
}
