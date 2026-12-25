package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type RecordUsage struct {
	Namespace domain.Namespace
	Usage     diskusage.Usage
}

func (c RecordUsage) AggregateID() string {
	return c.Namespace.String()
}

func (c RecordUsage) EventName() string {
	return "arrow.measured." + c.Namespace.String()
}

func (c RecordUsage) ShouldSnapshot() bool {
	return true
}

func (c RecordUsage) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("record usage: %w", asynxModels.ErrValidation)
	}
	if current.InstalledAt.IsZero() {
		return fmt.Errorf("record usage: not installed: %w", asynxModels.ErrValidation)
	}
	if current.Usage == nil {
		return nil
	}
	if current.Usage.IsSameSize(c.Usage) {
		return fmt.Errorf("record usage: nothing changed: %w", asynxModels.ErrValidation)
	}
	if current.Usage.MeasuredAt.After(c.Usage.MeasuredAt) {
		return fmt.Errorf("record usage: measured again since: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c RecordUsage) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	next := *current
	next.Usage = &c.Usage
	return next
}
