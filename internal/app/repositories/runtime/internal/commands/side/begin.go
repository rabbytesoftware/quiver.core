package side

import (
	"fmt"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/beside"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type Begin struct {
	Namespace   domain.Namespace
	ExecutionID string
	Method      string
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
	Ports       []string
}

func (c Begin) AggregateID() string {
	return c.Namespace.String()
}

func (c Begin) EventName() string {
	return "runtime.side_begun." + c.Namespace.String()
}

func (c Begin) ShouldSnapshot() bool {
	return true
}

func (c Begin) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.State != domain.ArrowStateRunning {
		return fmt.Errorf("begin side: %w", asynxModels.ErrValidation)
	}
	if slices.ContainsFunc(c.Steps, domainStep.OpensSurface) {
		return fmt.Errorf("begin side: %w", asynxModels.ErrValidation)
	}
	return beside.RequireNothing("begin side", current)
}

func (c Begin) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.SideRun = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    c.Method,
		Steps:     progress.Initial(c.Steps),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
		Ports:     c.Ports,
	}
	return next
}
