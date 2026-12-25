package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type InheritState struct {
	Namespace domain.Namespace
	Left      domainRuntime.ArrowRuntime
}

func (c InheritState) AggregateID() string {
	return c.Namespace.String()
}

func (c InheritState) EventName() string {
	return "runtime.inherited." + c.Namespace.String()
}

func (c InheritState) ShouldSnapshot() bool {
	return true
}

func (c InheritState) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if !isAtRest(c.Left) {
		return fmt.Errorf("inherit state: %s is %s: %w", c.Left.Ref, c.Left.State, asynxModels.ErrValidation)
	}
	if current != nil && current.State.IsInstalled() {
		return fmt.Errorf("inherit state: %s is %s: %w", c.Namespace, current.State, asynxModels.ErrValidation)
	}
	return nil
}

func isAtRest(
	left domainRuntime.ArrowRuntime,
) bool {
	isInstalled := left.State == domain.ArrowStateReady || left.State == domain.ArrowStateOutdated
	return isInstalled && left.Execution == nil && left.SideRun == nil
}

func (c InheritState) EmitEvent(
	_ *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := c.Left
	next.Ref = c.Namespace
	next.State = domain.ArrowStateReady
	next.PendingDepSync = row.PendingOrNone(domainRuntime.DepSyncInfo{KeptDeps: c.Left.PendingDeps().KeptDeps})
	return next
}
