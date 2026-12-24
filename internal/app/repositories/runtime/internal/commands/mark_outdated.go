package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type MarkOutdated struct {
	Namespace   domain.Namespace
	AddedDeps   []domain.Namespace
	RemovedDeps []domain.Namespace
}

func (c MarkOutdated) AggregateID() string  { return c.Namespace.String() }
func (c MarkOutdated) EventName() string    { return "runtime.outdated." + c.Namespace.String() }
func (c MarkOutdated) ShouldSnapshot() bool { return true }

// Validate accepts Outdated alongside Ready: a dependency-graph change can
// land on an arrow the version-drift path already moved to Outdated, and
// that arrow is still installed and idle, the state this command actually
// cares about. EmitEvent overwrites PendingDepSync unconditionally either
// way, so the dependency-sync signal this command exists to carry is never
// lost regardless of which "outdated" reason got there first.
func (c MarkOutdated) Validate(current *domainRuntime.ArrowRuntime) error {
	if current != nil &&
		current.State != domain.ArrowStateReady &&
		current.State != domain.ArrowStateOutdated {
		return fmt.Errorf("mark outdated: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c MarkOutdated) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := row.Carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateOutdated
	next.Execution = nil
	next.PendingDepSync = &domainRuntime.DepSyncInfo{
		AddedDeps:   c.AddedDeps,
		RemovedDeps: c.RemovedDeps,
	}
	return next
}
