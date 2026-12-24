package side

import (
	"cmp"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type End struct {
	Namespace   domain.Namespace
	ExecutionID string
	Outcome     domainRuntime.ExecutionOutcome
	Unended     *domainRuntime.Process
}

func (c End) AggregateID() string {
	return c.Namespace.String()
}

func (c End) EventName() string {
	return "runtime.side_ended." + c.Namespace.String()
}

func (c End) ShouldSnapshot() bool {
	return true
}

func (c End) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return requireCurrent("end side", current, c.ExecutionID)
}

func (c End) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.SideRun = nil
	next.Unended = cmp.Or(c.Unended, current.Unended)
	next.LastSideReturn = row.Return(*current.SideRun, c.Outcome)
	return next
}
