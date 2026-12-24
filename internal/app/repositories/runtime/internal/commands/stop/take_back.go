package stop

import (
	"cmp"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type TakeBack struct {
	Namespace  domain.Namespace
	Recognised *domainRuntime.Process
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
	isStopping := current != nil && current.State == domain.ArrowStateStopping && current.Execution != nil
	if !isStopping || c.process(current) == nil {
		return fmt.Errorf("take back: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c TakeBack) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return row.TakenBack(current, *c.process(current))
}

func (c TakeBack) process(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.Process {
	return cmp.Or(c.Recognised, current.Process)
}
