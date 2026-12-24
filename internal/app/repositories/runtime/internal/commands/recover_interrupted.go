package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecoverInterrupted struct {
	Namespace   domain.Namespace
	ExecutionID string
}

func (c RecoverInterrupted) AggregateID() string {
	return c.Namespace.String()
}

func (c RecoverInterrupted) EventName() string {
	return "runtime.recovered." + c.Namespace.String()
}

func (c RecoverInterrupted) ShouldSnapshot() bool {
	return true
}

func (c RecoverInterrupted) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("recover interrupted: %w", asynxModels.ErrValidation)
	}
	if executionOf(current).ID != c.ExecutionID {
		return row.Superseded("recover interrupted")
	}
	isFree := current.State == domain.ArrowStateDetached && current.Process != nil && !current.Process.IsIdentified()
	if isFree {
		return nil
	}
	switch current.State {
	case domain.ArrowStateInstalling,
		domain.ArrowStateUninstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateRunning,
		domain.ArrowStateStopping,
		domain.ArrowStateDraining:
		return nil
	case domain.ArrowStateAbsent,
		domain.ArrowStateReady,
		domain.ArrowStateDetached,
		domain.ArrowStateRemoved,
		domain.ArrowStateOutdated:
	}
	return fmt.Errorf("recover interrupted: %w", asynxModels.ErrValidation)
}

func (c RecoverInterrupted) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := row.Carried(current)
	next.Ref = c.Namespace
	next.State = stableStateFor(current.State)
	next.Execution = nil
	next.PendingDepSync = nil
	next.Process = nil
	return next
}

func stableStateFor(s domain.ArrowState) domain.ArrowState {
	switch s {
	case domain.ArrowStateInstalling,
		domain.ArrowStateUninstalling,
		domain.ArrowStateUpdating:
		return domain.ArrowStateAbsent
	case domain.ArrowStateRunning,
		domain.ArrowStateStopping,
		domain.ArrowStateDraining,
		domain.ArrowStateAbsent,
		domain.ArrowStateReady,
		domain.ArrowStateDetached,
		domain.ArrowStateRemoved,
		domain.ArrowStateOutdated:
		return domain.ArrowStateReady
	}
	return domain.ArrowStateReady
}

func executionOf(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.Execution {
	if current == nil || current.Execution == nil {
		return domainRuntime.Execution{}
	}
	return *current.Execution
}
