package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type SetSurface struct {
	Namespace   domain.Namespace
	ExecutionID string
	Surface     domainRuntime.Surface
}

func (c SetSurface) AggregateID() string {
	return c.Namespace.String()
}

func (c SetSurface) EventName() string {
	return "runtime.surface_set." + c.Namespace.String()
}

func (c SetSurface) ShouldSnapshot() bool {
	return true
}

func (c SetSurface) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return row.RequireRun("set surface", current, c.ExecutionID)
}

func (c SetSurface) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.Surface = &c.Surface
	return row.WithRun(current, run)
}
