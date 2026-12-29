package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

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
	isStopping := current != nil && current.State == domain.ArrowStateStopping && current.Execution != nil
	if !isStopping || current.Process == nil {
		return fmt.Errorf("take back: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c TakeBack) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return takenBack(current, *current.Process)
}
