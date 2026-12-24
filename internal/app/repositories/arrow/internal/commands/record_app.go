package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type RecordApp struct {
	Namespace domain.Namespace
	Placed    *bool
}

func (c RecordApp) AggregateID() string {
	return c.Namespace.String()
}

func (c RecordApp) EventName() string {
	return "arrow.app_recorded." + c.Namespace.String()
}

func (c RecordApp) ShouldSnapshot() bool {
	return true
}

func (c RecordApp) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("record app: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c RecordApp) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.AppPlaced = c.Placed
	return next
}
