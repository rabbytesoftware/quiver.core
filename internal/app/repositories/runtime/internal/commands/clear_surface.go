package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type ClearSurface struct {
	Namespace   domain.Namespace
	ExecutionID string
}

func (c ClearSurface) AggregateID() string {
	return c.Namespace.String()
}

func (c ClearSurface) EventName() string {
	return "runtime.surface_cleared." + c.Namespace.String()
}

func (c ClearSurface) ShouldSnapshot() bool {
	return true
}

func (c ClearSurface) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return row.RequireRun("clear surface", current, c.ExecutionID)
}

func (c ClearSurface) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.Surface = nil
	return row.WithRun(current, run)
}
