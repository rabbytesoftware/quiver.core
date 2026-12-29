package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type EndSide struct {
	Namespace   domain.Namespace
	ExecutionID string
	Outcome     domainRuntime.ExecutionOutcome
}

func (c EndSide) AggregateID() string {
	return c.Namespace.String()
}

func (c EndSide) EventName() string {
	return "runtime.side_ended." + c.Namespace.String()
}

func (c EndSide) ShouldSnapshot() bool {
	return true
}

func (c EndSide) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return requireSideRun("end side", current, c.ExecutionID)
}

func (c EndSide) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.SideRun = nil
	next.LastSideReturn = returnOf(*current.SideRun, c.Outcome)
	return next
}

func requireSideRun(
	op string,
	current *domainRuntime.ArrowRuntime,
	executionID string,
) error {
	if current == nil || current.SideRun == nil || current.SideRun.ID != executionID {
		return superseded(op)
	}
	return nil
}
