package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecoverInterrupted struct {
	Namespace domain.Namespace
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

func (c RecoverInterrupted) Validate(current *domainRuntime.ArrowRuntime) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("recover interrupted: %w", asynxModels.ErrValidation)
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
	return domainRuntime.ArrowRuntime{
		Ref:            c.Namespace,
		State:          stableStateFor(current.State),
		Execution:      nil,
		LastReturn:     current.LastReturn,
		PendingDepSync: current.PendingDepSync,
	}
}

func stableStateFor(
	interrupted domain.ArrowState,
) domain.ArrowState {
	if interrupted == domain.ArrowStateInstalling {
		return domain.ArrowStateAbsent
	}
	return domain.ArrowStateReady
}
