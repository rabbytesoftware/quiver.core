package commands

import (
	"fmt"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MarkUninstalled struct {
	Namespace domain.Namespace
}

func (c MarkUninstalled) AggregateID() string {
	return c.Namespace.String()
}

func (c MarkUninstalled) EventName() string {
	return "arrow.uninstalled." + c.Namespace.String()
}

func (c MarkUninstalled) ShouldSnapshot() bool {
	return true
}

func (c MarkUninstalled) Validate(
	current *domain.Arrow,
) error {
	if current == nil {
		return fmt.Errorf("mark uninstalled: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c MarkUninstalled) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	updated := *current
	updated.InstalledAt = time.Time{}
	updated.Usage = nil
	updated.AppPlaced = nil
	updated.Dropped, updated.Brought = false, false
	return updated
}
