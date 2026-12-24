package commands

import (
	"fmt"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type BeginSide struct {
	Namespace   domain.Namespace
	ExecutionID string
	Method      string
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
}

func (c BeginSide) AggregateID() string {
	return c.Namespace.String()
}

func (c BeginSide) EventName() string {
	return "runtime.side_begun." + c.Namespace.String()
}

func (c BeginSide) ShouldSnapshot() bool {
	return true
}

func (c BeginSide) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.State != domain.ArrowStateRunning {
		return fmt.Errorf("begin side: %w", asynxModels.ErrValidation)
	}
	if slices.ContainsFunc(c.Steps, domainStep.OpensSurface) {
		return fmt.Errorf("begin side: %w", asynxModels.ErrValidation)
	}
	return requireNothingBeside("begin side", current)
}

func (c BeginSide) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.SideRun = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    c.Method,
		Steps:     initialSteps(c.Steps),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
	}
	return next
}
