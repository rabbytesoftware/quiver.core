package commands

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type EndExecution struct {
	Namespace   domain.Namespace
	ExecutionID string
	Outcome     domainRuntime.ExecutionOutcome
	Left        *domainRuntime.Process
}

func (c EndExecution) AggregateID() string {
	return c.Namespace.String()
}

func (c EndExecution) EventName() string {
	return "runtime.ended." + c.Namespace.String()
}

func (c EndExecution) ShouldSnapshot() bool {
	return true
}

func (c EndExecution) Validate(current *domainRuntime.ArrowRuntime) error {
	return requireCurrentExecution("end execution", current, c.ExecutionID)
}

func (c EndExecution) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	run := *current.Execution
	next := *current
	next.State = stateAfterEnd(run.Method, c.Outcome)
	next.Execution = nil
	next.Process = nil
	if c.Left != nil {
		next = goingOn(current, *c.Left)
	}
	next.LastReturn = returnOf(run, c.Outcome)
	return next
}

func goingOn(
	current *domainRuntime.ArrowRuntime,
	left domainRuntime.Process,
) domainRuntime.ArrowRuntime {
	if !left.IsIdentified() {
		return detached(current, left)
	}
	next := takenBack(current, left)
	if current.Process == nil && isBetweenSteps(*next.Execution) {
		next.Process, next.Execution.Family = nil, domainRuntime.Family{}
	}
	return next
}

func isBetweenSteps(
	run domainRuntime.Execution,
) bool {
	if run.IsOver || len(run.Steps) == 0 || run.Steps[0].Status == domainRuntime.StepStatusPending {
		return false
	}
	return !slices.ContainsFunc(run.Steps, func(
		step domainRuntime.StepProgress,
	) bool {
		return step.Status == domainRuntime.StepStatusRunning
	})
}

func stateAfterEnd(method string, outcome domainRuntime.ExecutionOutcome) domain.ArrowState {
	switch method {
	case domain.MethodInstall:
		if outcome == domainRuntime.ExecutionOutcomeSuccess {
			return domain.ArrowStateReady
		}
		return domain.ArrowStateAbsent
	case domain.MethodUninstall:
		if outcome == domainRuntime.ExecutionOutcomeSuccess {
			return domain.ArrowStateAbsent
		}
		return domain.ArrowStateReady
	default:
		return domain.ArrowStateReady
	}
}
