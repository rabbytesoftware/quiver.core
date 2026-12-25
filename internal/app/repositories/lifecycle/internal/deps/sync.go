package deps

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
	added, dropped := changeOf(d.graph, rt.PendingDeps(), current, target)
	if len(added) == 0 && len(dropped) == 0 {
		return nil
	}
	if err := d.runtime.MarkOutdated(ctx, job.Namespace, added, dropped); err != nil {
		return fmt.Errorf("mark outdated: %w", err)
	}
	return d.InstallSynced(ctx, job, added)
}

func changeOf(
	graph Graph,
	pending domainRuntime.DepSyncInfo,
	current *domain.Arrow,
	target *domain.Arrow,
) (added, dropped []domain.Namespace) {
	diff := graph.DiffDeps(current, target)
	declared := graph.Declared(target)
	isDropped := func(name domain.Namespace) bool { return !slices.Contains(declared, name) }
	added = slices.DeleteFunc(joined(pending.AddedDeps, diff.Added), isDropped)
	return added, undeclared(joined(pending.AddedDeps, pending.RemovedDeps, pending.LeftDeps, diff.Removed), declared)
}

func undeclared(
	names []domain.Namespace,
	declared []domain.Namespace,
) []domain.Namespace {
	isDeclared := func(name domain.Namespace) bool { return slices.Contains(declared, name) }
	return slices.DeleteFunc(slices.Clone(names), isDeclared)
}

func joined(
	lists ...[]domain.Namespace,
) []domain.Namespace {
	names := slices.Concat(lists...)
	slices.Sort(names)
	return slices.Compact(names)
}
