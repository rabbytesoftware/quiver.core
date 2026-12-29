package commands

import (
	"fmt"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type RecordStars struct {
	Namespace domain.Namespace
	Stars     *int
	CheckedAt time.Time
}

func (c RecordStars) AggregateID() string {
	return c.Namespace.String()
}

func (c RecordStars) EventName() string {
	return "arrow.stars_checked." + c.Namespace.String()
}

func (c RecordStars) ShouldSnapshot() bool {
	return true
}

func (c RecordStars) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("record stars: %w", asynxModels.ErrValidation)
	}
	if current.StarsCheckedAt.After(c.CheckedAt) {
		return fmt.Errorf("record stars: checked again since: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c RecordStars) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.Stars = c.Stars
	next.StarsCheckedAt = c.CheckedAt
	return next
}
