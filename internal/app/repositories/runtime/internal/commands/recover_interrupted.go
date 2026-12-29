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

func (c RecoverInterrupted) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	if unstopped := stoppingRun(current.Execution); unstopped != nil {
		return domainRuntime.ArrowRuntime{
			Ref:        c.Namespace,
			State:      domain.ArrowStateRunning,
			Execution:  unstopped,
			LastReturn: current.LastReturn,
		}
	}
	return domainRuntime.ArrowRuntime{
		Ref:        c.Namespace,
		State:      stableStateFor(current.State),
		Execution:  nil,
		LastReturn: returnKeepingRun(current),
	}
}

func stoppingRun(
	stop *domainRuntime.Execution,
) *domainRuntime.Execution {
	if stop == nil || stop.Stopping == nil || stop.Stopping.PID == 0 {
		return nil
	}
	return stop.Stopping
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
