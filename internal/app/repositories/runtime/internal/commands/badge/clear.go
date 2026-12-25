package badge

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Clear struct {
	Namespace domain.Namespace
}

func (c Clear) AggregateID() string {
	return c.Namespace.String()
}

func (c Clear) EventName() string {
	return "runtime.outdated_cleared." + c.Namespace.String()
}

func (c Clear) ShouldSnapshot() bool {
	return true
}

func (c Clear) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("clear version outdated: %w", asynxModels.ErrValidation)
	}
	if current.Execution != nil {
		return fmt.Errorf("clear version outdated: %w", asynxModels.ErrValidation)
	}
	if current.State != domain.ArrowStateOutdated {
		return fmt.Errorf("clear version outdated: %w", asynxModels.ErrValidation)
	}
	if current.NeedsDependencies() {
		return fmt.Errorf("clear version outdated: %w", asynxModels.ErrValidation)
	}

	return nil
}

func (c Clear) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := row.Carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateReady
	return next
}
