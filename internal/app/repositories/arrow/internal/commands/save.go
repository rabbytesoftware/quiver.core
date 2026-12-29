package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type SaveArrow struct {
	Row domain.Arrow
}

func (c SaveArrow) AggregateID() string {
	return c.Row.Namespace.String()
}

func (c SaveArrow) EventName() string {
	return "arrow.added." + c.Row.Namespace.String()
}

func (c SaveArrow) ShouldSnapshot() bool {
	return true
}

func (c SaveArrow) Validate(
	_ *domain.Arrow,
) error {
	if c.Row.Namespace.Ref() == "" {
		return fmt.Errorf("save arrow: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c SaveArrow) EmitEvent(
	_ *domain.Arrow,
) domain.Arrow {
	return c.Row
}
