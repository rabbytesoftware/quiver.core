package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type BeginInstall struct {
	Namespace   domain.Namespace
	ExecutionID string
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
	JobID       string
	Holding     string
}

func (c BeginInstall) AggregateID() string  { return c.Namespace.String() }
func (c BeginInstall) EventName() string    { return "runtime.begun." + c.Namespace.String() }
func (c BeginInstall) ShouldSnapshot() bool { return true }

func (c BeginInstall) Validate(current *domainRuntime.ArrowRuntime) error {
	if current == nil || current.Ref == "" {
		return nil
	}
	if current.Execution != nil {
		return fmt.Errorf("begin install: %w", asynxModels.ErrValidation)
	}
	switch current.State { //nolint:exhaustive
	case domain.ArrowStateAbsent, domain.ArrowStateRemoved:
		return nil
	default:
	}
	return fmt.Errorf("begin install: %w", asynxModels.ErrValidation)
}

func (c BeginInstall) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := row.Carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateInstalling
	next.Execution = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    domain.MethodInstall,
		Steps:     row.Pending(c.Steps),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
		JobID:     c.JobID,
		Holding:   c.Holding,
	}
	next.LastReturn = nil
	next.PendingDepSync = row.TouchedByInstall(current)
	next.Process = nil
	next.NeedsLeft = false
	return next
}
