package commands

import (
	"fmt"
	"maps"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type BeginBeside struct {
	Namespace   domain.Namespace
	ExecutionID string
	Method      string
	AvailableIn []domain.ArrowState
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
}

func (c BeginBeside) AggregateID() string {
	return c.Namespace.String()
}

func (c BeginBeside) EventName() string {
	return "runtime.begun_beside." + c.Namespace.String()
}

func (c BeginBeside) ShouldSnapshot() bool {
	return true
}

func (c BeginBeside) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	isRunning := current != nil && current.State == domain.ArrowStateRunning && current.Execution != nil
	if !isRunning || current.Execution.ID == "" || current.Execution.Beside != nil {
		return fmt.Errorf("begin beside: %w", asynxModels.ErrValidation)
	}
	if c.Method == current.Execution.Method {
		return fmt.Errorf("begin beside: %w", asynxModels.ErrValidation)
	}
	if !slices.Contains(c.AvailableIn, domain.ArrowStateRunning) || slices.ContainsFunc(c.Steps, hasSurface) {
		return fmt.Errorf("begin beside: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c BeginBeside) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next, run := *current, *current.Execution
	run.Beside = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    c.Method,
		Steps:     initialSteps(c.Steps),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
	}
	run.Variables = c.withValuesOf(current.Execution)
	next.Execution = &run
	return next
}

func (c BeginBeside) withValuesOf(
	run *domainRuntime.Execution,
) map[string]string {
	values := make(map[string]string, len(run.Variables)+len(c.Variables))
	maps.Copy(values, c.Variables)
	maps.Copy(values, run.Variables)
	return values
}

func hasSurface(
	step domainStep.Step,
) bool {
	run, isRun := step.(domainStep.RunStep)
	return isRun && run.UI != nil
}
