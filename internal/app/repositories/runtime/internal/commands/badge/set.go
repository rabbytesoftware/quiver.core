package badge

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Set struct {
	Namespace domain.Namespace
}

func (c Set) AggregateID() string {
	return c.Namespace.String()
}

func (c Set) EventName() string {
	return "runtime.outdated." + c.Namespace.String()
}

func (c Set) ShouldSnapshot() bool {
	return true
}

func (c Set) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("mark version outdated: %w", asynxModels.ErrValidation)
	}
	if current.Execution != nil {
		return fmt.Errorf("mark version outdated: %w", asynxModels.ErrValidation)
	}
	if current.State != domain.ArrowStateReady && current.State != domain.ArrowStateOutdated {
		return fmt.Errorf("mark version outdated: %w", asynxModels.ErrValidation)
	}

	return nil
}

func (c Set) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := row.Carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateOutdated
	return next
}
