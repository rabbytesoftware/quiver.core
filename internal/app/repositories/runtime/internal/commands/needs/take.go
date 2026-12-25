package needs

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Take struct {
	Namespace domain.Namespace
}

func (c Take) AggregateID() string {
	return c.Namespace.String()
}

func (c Take) EventName() string {
	return "runtime.needs_taken." + c.Namespace.String()
}

func (c Take) ShouldSnapshot() bool {
	return true
}

func (c Take) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || !current.NeedsLeft {
		return fmt.Errorf("take needs: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c Take) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.NeedsLeft = false
	return next
}
