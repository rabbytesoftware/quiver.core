package dropping

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (d *Dropping) letGoBeside(
	ctx context.Context,
	waiting []downloadjob.Job,
	rows []domain.Arrow,
) {
	for _, row := range newestFirst(rows) {
		concerns := func(job downloadjob.Job) bool { return d.concerns(job, row.Namespace, rows) }
		if slices.ContainsFunc(waiting, concerns) {
			continue
		}
		_, err := d.letGoIfDropped(ctx, row.Namespace)
		noteLeft(ctx, row.Namespace, err)
	}
}

func (d *Dropping) concerns(
	job downloadjob.Job,
	ns domain.Namespace,
	rows []domain.Arrow,
) bool {
	isOfTheJob := slices.Contains(job.Names(), ns) || slices.Contains(rowsOf(job.Retired, rows), ns)
	target := d.Manifests.Target(job.Namespace, job.Target)
	return isOfTheJob || target == nil || target.Arrow.Targets[d.platform].Allows(ns)
}
