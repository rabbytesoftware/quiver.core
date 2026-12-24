package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type TakeNeeds struct {
	Namespace domain.Namespace
}

func (c TakeNeeds) AggregateID() string {
	return c.Namespace.String()
}

func (c TakeNeeds) EventName() string {
	return "runtime.needs_taken." + c.Namespace.String()
}

func (c TakeNeeds) ShouldSnapshot() bool {
	return true
}

func (c TakeNeeds) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || !current.NeedsLeft {
		return fmt.Errorf("take needs: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c TakeNeeds) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.NeedsLeft = false
	return next
}
