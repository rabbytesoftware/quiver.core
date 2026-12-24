package stop

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type TakeBack struct {
	Namespace domain.Namespace
}

func (c TakeBack) AggregateID() string {
	return c.Namespace.String()
}

func (c TakeBack) EventName() string {
	return "runtime.recovered." + c.Namespace.String()
}

func (c TakeBack) ShouldSnapshot() bool {
	return true
}

func (c TakeBack) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.State != domain.ArrowStateStopping || current.Execution == nil || current.Process == nil {
		return fmt.Errorf("take back: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c TakeBack) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return row.TakenBack(current, *current.Process)
}
