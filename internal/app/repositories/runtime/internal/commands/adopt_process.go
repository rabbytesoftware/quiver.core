package commands

import (
	"fmt"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type AdoptProcess struct {
	Namespace    domain.Namespace
	ExecutionID  string
	PID          int
	StartedAt    time.Time
	HasInterface bool
}

func (c AdoptProcess) AggregateID() string {
	return c.Namespace.String()
}

func (c AdoptProcess) EventName() string {
	return "runtime.begun." + c.Namespace.String()
}

func (c AdoptProcess) ShouldSnapshot() bool {
	return true
}

func (c AdoptProcess) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Execution != nil || c.PID <= 0 || c.StartedAt.IsZero() {
		return fmt.Errorf("adopt process: %w", asynxModels.ErrValidation)
	}
	resting := current.State == domain.ArrowStateReady || current.State == domain.ArrowStateDetached
	if !resting && !isVersionDriftOutdated(current) {
		return fmt.Errorf("adopt process: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AdoptProcess) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.State = domain.ArrowStateRunning
	next.Execution = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    domain.MethodExecute,
		PID:       c.PID,
		StartedAt: c.StartedAt,
	}
	next.Process = &domainRuntime.Process{PID: c.PID, StartedAt: c.StartedAt, HasInterface: c.HasInterface}
	return next
}
