package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecordUnended struct {
	Namespace domain.Namespace
	Unended   domainRuntime.Processes
}

func (c RecordUnended) AggregateID() string {
	return c.Namespace.String()
}

func (c RecordUnended) EventName() string {
	return "runtime.unended_recorded." + c.Namespace.String()
}

func (c RecordUnended) ShouldSnapshot() bool {
	return true
}

func (c RecordUnended) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("record unended: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c RecordUnended) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.Unended = current.Unended.With(c.Unended...)
	return next
}
