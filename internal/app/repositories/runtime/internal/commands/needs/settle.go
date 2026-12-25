package needs

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Settle struct {
	Namespace domain.Namespace
	Pending   domainRuntime.DepSyncInfo
}

func (c Settle) AggregateID() string {
	return c.Namespace.String()
}

func (c Settle) EventName() string {
	return "runtime.deps_settled." + c.Namespace.String()
}

func (c Settle) ShouldSnapshot() bool {
	return true
}

func (c Settle) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("settle dep sync: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c Settle) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.PendingDepSync = row.PendingOrNone(c.Pending)
	return next
}
