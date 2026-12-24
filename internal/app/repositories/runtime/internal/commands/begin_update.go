package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/beside"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type BeginUpdate struct {
	Namespace   domain.Namespace
	ExecutionID string
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
}

func (c BeginUpdate) AggregateID() string  { return c.Namespace.String() }
func (c BeginUpdate) EventName() string    { return "runtime.begun." + c.Namespace.String() }
func (c BeginUpdate) ShouldSnapshot() bool { return true }

func (c BeginUpdate) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("begin update: %w", asynxModels.ErrValidation)
	}
	if current.State != domain.ArrowStateOutdated && current.State != domain.ArrowStateReady {
		return fmt.Errorf("begin update: %w", asynxModels.ErrValidation)
	}
	return beside.RequireNothing("begin update", current)
}

func (c BeginUpdate) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateUpdating
	next.Execution = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    domain.MethodUpdate,
		Steps:     progress.Initial(c.Steps),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
	}
	next.PendingDepSync = nil
	next.Process = nil
	return next
}
