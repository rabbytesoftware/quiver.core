package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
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

func (c EndExecution) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return row.RequireCurrent("end execution", current, c.ExecutionID)
}

func (c EndExecution) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Execution
	next := *current
	next.State = stateAfterEnd(run.Method, c.Outcome)
	next.Execution = nil
	next.Process = nil
	if c.Left != nil {
		next = goingOn(current, *c.Left)
	}
	next.PendingDepSync = row.PendingAfterRun(current, c.Outcome)
	next.NeedsLeft = next.State == domain.ArrowStateAbsent && run.Method == domain.MethodUninstall
	next.LastReturn = row.Return(run, c.Outcome)
	if run.JobID != "" {
		next.LastJobReturn = next.LastReturn
	}
	return next
}

func goingOn(
	current *domainRuntime.ArrowRuntime,
	left domainRuntime.Process,
) domainRuntime.ArrowRuntime {
	if !left.IsIdentified() {
		return row.Detached(current, left)
	}
	return row.TakenBack(current, left)
}

func stateAfterEnd(
	method string,
	outcome domainRuntime.ExecutionOutcome,
) domain.ArrowState {
	isDone := outcome == domainRuntime.ExecutionOutcomeSuccess
	if (method == domain.MethodInstall && !isDone) || (method == domain.MethodUninstall && isDone) {
		return domain.ArrowStateAbsent
	}
	return domain.ArrowStateReady
}
