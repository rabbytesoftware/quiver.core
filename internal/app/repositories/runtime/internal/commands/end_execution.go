package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type EndExecution struct {
	Namespace   domain.Namespace
	ExecutionID string
	Outcome     domainRuntime.ExecutionOutcome
	StillRuns   bool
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
	exec := current.Execution

	ret := domainRuntime.Return{
		ExecutionID: exec.ID,
		Method:      exec.Method,
		Outcome:     c.Outcome,
		Steps:       exec.Steps,
		Variables:   exec.Variables,
	}

	newState := stateAfterEnd(exec.Method, c.Outcome)
	unstopped := c.unstoppedRun(exec)
	if unstopped != nil {
		newState = domain.ArrowStateRunning
	}

	return domainRuntime.ArrowRuntime{
		Ref:            c.Namespace,
		State:          newState,
		Execution:      unstopped,
		LastReturn:     &ret,
		PendingDepSync: current.PendingDepSync,
	}
}

func (c EndExecution) unstoppedRun(
	stop *domainRuntime.Execution,
) *domainRuntime.Execution {
	if !c.StillRuns || stop.Stopping == nil {
		return nil
	}
	run := *stop.Stopping
	run.ID = stop.ID
	return &run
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
