package deps

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (d *deps) SyncTargetDeps(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target *domain.Arrow,
) error {
	rt, err := d.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	added, dropped, err := d.changeOf(ctx, rt.PendingDeps(), current, target)
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	if len(added) == 0 && len(dropped) == 0 {
		return nil
	}
	if err := d.runtime.MarkOutdated(ctx, job.Namespace, added, dropped); err != nil {
		return fmt.Errorf("mark outdated: %w", err)
	}
	return d.InstallSynced(ctx, job, added)
}
