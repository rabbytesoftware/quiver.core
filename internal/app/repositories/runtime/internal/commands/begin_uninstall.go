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

type BeginUninstall struct {
	Namespace   domain.Namespace
	ExecutionID string
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
}

func (c BeginUninstall) AggregateID() string  { return c.Namespace.String() }
func (c BeginUninstall) EventName() string    { return "runtime.begun." + c.Namespace.String() }
func (c BeginUninstall) ShouldSnapshot() bool { return true }

func (c BeginUninstall) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("begin uninstall: %w", asynxModels.ErrValidation)
	}
	if current.State != domain.ArrowStateReady && current.State != domain.ArrowStateOutdated {
		return fmt.Errorf("begin uninstall: %w", asynxModels.ErrValidation)
	}
	if current.Execution != nil {
		return fmt.Errorf("begin uninstall: %w", asynxModels.ErrValidation)
	}
	return beside.RequireNothing("begin uninstall", current)
}

func (c BeginUninstall) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateUninstalling
	next.Execution = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    domain.MethodUninstall,
		Steps:     progress.Initial(c.Steps),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
	}
	next.PendingDepSync = nil
	next.Process = nil
	return next
}
