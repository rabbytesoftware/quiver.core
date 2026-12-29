package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Inherit struct {
	Runtime domainRuntime.ArrowRuntime
}

func (c Inherit) AggregateID() string {
	return c.Runtime.Ref.String()
}

func (c Inherit) EventName() string {
	return "runtime.recovered." + c.Runtime.Ref.String()
}

func (c Inherit) ShouldSnapshot() bool {
	return true
}

func (c Inherit) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if c.Runtime.Execution != nil || (current != nil && current.Execution != nil) {
		return fmt.Errorf("inherit: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c Inherit) EmitEvent(
	_ *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return c.Runtime
}
