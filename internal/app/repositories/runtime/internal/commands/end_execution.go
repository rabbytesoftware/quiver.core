package commands

import (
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
	if hasStartedAnother(current, left) {
		return takenBack(current, *current.Process)
	}
	return takenBack(current, left)
}

func hasStartedAnother(
	current *domainRuntime.ArrowRuntime,
	left domainRuntime.Process,
) bool {
	stopped := current.Execution.Stops
	if stopped == nil || !stopped.IsIdentified() || current.Process == nil {
		return false
	}
	return stopped.FirstOne() != left.FirstOne()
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
