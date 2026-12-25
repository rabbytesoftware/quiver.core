package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Retarget struct {
	Previous domain.Arrow
	Next     domain.Arrow
}

func (c Retarget) AggregateID() string {
	return c.Next.Namespace.String()
}

func (c Retarget) EventName() string {
	return "arrow.retargeted." + c.Next.Namespace.String()
}

func (c Retarget) ShouldSnapshot() bool {
	return true
}

func (c Retarget) Validate(
	current *domain.Arrow,
) error {
	if current != nil {
		return fmt.Errorf("retarget: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c Retarget) EmitEvent(
	_ *domain.Arrow,
) domain.Arrow {
	next := c.Next
	next.InstalledAt = c.Previous.InstalledAt
	next.UserInstalled = c.Previous.UserInstalled
	next.Dropped, next.Brought = c.Previous.Dropped, c.Previous.Brought
	next.LastUsedAt = c.Previous.LastUsedAt
	next.Stars = c.Previous.Stars
	next.StarsCheckedAt = c.Previous.StarsCheckedAt
	next.Available = nil
	next.Usage = c.Previous.Usage
	next.AppPlaced = c.Previous.AppPlaced
	next.SwitchedFrom = c.Previous.Namespace
	return next
}
