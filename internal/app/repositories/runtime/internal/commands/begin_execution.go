package commands

import (
	"fmt"
	"maps"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

// BeginExecution starts a custom or built-in execute method from an installed,
// idle arrow — Ready, or the version-drift flavour of Outdated that means the
// same thing with a badge on it (see isVersionDriftOutdated).
// For install/uninstall/stop/update use the dedicated Begin* commands.
type BeginExecution struct {
	Namespace   domain.Namespace
	ExecutionID string
	Method      string
	AvailableIn []domain.ArrowState
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
}

func (c BeginExecution) AggregateID() string {
	return c.Namespace.String()
}

func (c BeginExecution) EventName() string {
	return "runtime.begun." + c.Namespace.String()
}

func (c BeginExecution) ShouldSnapshot() bool {
	return true
}

func (c BeginExecution) Validate(current *domainRuntime.ArrowRuntime) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("begin execution: %w", asynxModels.ErrValidation)
	}
	if current.Execution != nil {
		return fmt.Errorf("begin execution: %w", asynxModels.ErrValidation)
	}
	if len(c.AvailableIn) == 0 {
		if current.State != domain.ArrowStateReady && !isVersionDriftOutdated(current) {
			return fmt.Errorf("begin execution: %w", asynxModels.ErrValidation)
		}
		return nil
	}
	for _, s := range c.AvailableIn {
		if s == current.State {
			return nil
		}
		if s == domain.ArrowStateReady && isVersionDriftOutdated(current) {
			return nil
		}
	}
	return fmt.Errorf("begin execution: %w", asynxModels.ErrValidation)
}

// isVersionDriftOutdated reports Outdated caused only by a passive version
// check, not by a PendingDepSync: the arrow itself is unchanged and still
// runnable, so this must not gate execution. A PendingDepSync does gate it —
// the lifecycle's dependency sync needs the aggregate to still be Outdated to consume
// it, so starting from there would strand the sync at Ready.
func isVersionDriftOutdated(current *domainRuntime.ArrowRuntime) bool {
	return current.State == domain.ArrowStateOutdated && current.PendingDepSync == nil
}

func (c BeginExecution) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:   c.Namespace,
		State: domain.ArrowStateRunning,
		Execution: &domainRuntime.Execution{
			ID:        c.ExecutionID,
			Method:    c.Method,
			Steps:     initialSteps(c.Steps),
			Variables: c.Variables,
			WorkDir:   c.WorkDir,
		},
		LastReturn: preserveLastReturn(current),
	}
}

func initialSteps(steps []domainStep.Step) []domainRuntime.StepProgress {
	result := make([]domainRuntime.StepProgress, len(steps))
	for i, s := range steps {
		result[i] = domainRuntime.StepProgress{
			Index:  i,
			Status: domainRuntime.StepStatusPending,
			Step:   s,
		}
	}
	return result
}

func preserveLastReturn(current *domainRuntime.ArrowRuntime) *domainRuntime.Return {
	if current == nil {
		return nil
	}
	return current.LastReturn
}

func returnKeepingRun(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.Return {
	if current.LastReturn == nil || current.Execution == nil {
		return current.LastReturn
	}
	kept := *current.LastReturn
	kept.Variables = make(map[string]string, len(current.Execution.Variables))
	maps.Copy(kept.Variables, current.Execution.Variables)
	maps.Copy(kept.Variables, current.LastReturn.Variables)
	return &kept
}
