package commands

import (
	"fmt"
	"slices"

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
	if current == nil || current.Ref == "" || current.Execution != nil {
		return fmt.Errorf("begin execution: %w", asynxModels.ErrValidation)
	}
	if !c.availableFrom(current) {
		return fmt.Errorf("begin execution: %w", asynxModels.ErrValidation)
	}
	if c.Method == domain.MethodExecute {
		return nil
	}
	return requireAlone("begin execution", current)
}

func (c BeginExecution) availableFrom(
	current *domainRuntime.ArrowRuntime,
) bool {
	state := current.State
	if isVersionDriftOutdated(current) {
		state = domain.ArrowStateReady
	}
	if len(c.AvailableIn) == 0 {
		return state == domain.ArrowStateReady
	}
	return slices.Contains(c.AvailableIn, state) || slices.Contains(c.AvailableIn, current.State)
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
	next := carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateRunning
	next.Execution = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    c.Method,
		Steps:     initialSteps(c.Steps),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
	}
	next.PendingDepSync = nil
	next.Process = nil
	return next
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
