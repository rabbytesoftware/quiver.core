package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type BeginStop struct {
	Namespace   domain.Namespace
	ExecutionID string
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
}

func (c BeginStop) AggregateID() string  { return c.Namespace.String() }
func (c BeginStop) EventName() string    { return "runtime.begun." + c.Namespace.String() }
func (c BeginStop) ShouldSnapshot() bool { return true }

func (c BeginStop) Validate(current *domainRuntime.ArrowRuntime) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
	}
	if current.Execution != nil && current.Execution.Method == domain.MethodStop {
		return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
	}
	switch current.State { //nolint:exhaustive
	case domain.ArrowStateRunning, domain.ArrowStateDetached:
		return nil
	default:
	}
	return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
}

func (c BeginStop) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	pid, startedAt := 0, ""
	var ports []string
	if current != nil && current.Execution != nil {
		pid, startedAt = current.Execution.PID, current.Execution.StartedAt
		ports = current.Execution.Ports
	}
	return domainRuntime.ArrowRuntime{
		Ref:   c.Namespace,
		State: domain.ArrowStateStopping,
		Execution: &domainRuntime.Execution{
			ID:        c.ExecutionID,
			Method:    domain.MethodStop,
			Steps:     initialSteps(c.Steps),
			Variables: c.Variables,
			PID:       pid,
			StartedAt: startedAt,
			WorkDir:   c.WorkDir,
			Ports:     ports,
			Stopping:  current.Execution,
		},
		LastReturn: preserveLastReturn(current),
	}
}
