package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MarkDropped struct {
	Namespace domain.Namespace
}

func (c MarkDropped) AggregateID() string {
	return c.Namespace.String()
}

func (c MarkDropped) EventName() string {
	return "arrow.dropped." + c.Namespace.String()
}

func (c MarkDropped) ShouldSnapshot() bool {
	return true
}

func (c MarkDropped) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("mark dropped: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c MarkDropped) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.Dropped = !current.UserInstalled
	return next
}
