package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecordDetached struct {
	Namespace domain.Namespace
}

func (c RecordDetached) AggregateID() string {
	return c.Namespace.String()
}

func (c RecordDetached) EventName() string {
	return "runtime.detached." + c.Namespace.String()
}

func (c RecordDetached) ShouldSnapshot() bool {
	return true
}

func (c RecordDetached) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("record detached: %w", asynxModels.ErrValidation)
	}
	if !current.State.CanTransitionTo(domain.ArrowStateDetached) {
		return fmt.Errorf("record detached: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c RecordDetached) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	process := current.Process
	if process == nil {
		run := executionOf(current)
		process = &domainRuntime.Process{Family: run.Family}
		process.Own = []string{run.WorkDir}
	}
	next := row.Detached(current, *process)
	next.PendingDepSync = nil
	return next
}
