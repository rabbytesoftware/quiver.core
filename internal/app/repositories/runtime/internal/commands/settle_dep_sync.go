package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type SettleDepSync struct {
	Namespace domain.Namespace
	Pending   domainRuntime.DepSyncInfo
}

func (c SettleDepSync) AggregateID() string {
	return c.Namespace.String()
}

func (c SettleDepSync) EventName() string {
	return "runtime.deps_settled." + c.Namespace.String()
}

func (c SettleDepSync) ShouldSnapshot() bool {
	return true
}

func (c SettleDepSync) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("settle dep sync: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c SettleDepSync) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.PendingDepSync = row.PendingOrNone(c.Pending)
	return next
}
