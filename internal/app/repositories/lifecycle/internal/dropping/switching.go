package dropping

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (d *Dropping) droppedBySwitch(
	ctx context.Context,
	job downloadjob.Job,
	target *manifest.Fetched,
) ([]domain.Namespace, error) {
	if target == nil {
		return []domain.Namespace{job.Namespace}, nil
	}
	retired, err := d.retiredBy(ctx, job, *target.Arrow)
	return append(retired, job.Namespace), err
}

func (d *Dropping) retiredBy(
	ctx context.Context,
	job downloadjob.Job,
	target domain.Arrow,
) ([]domain.Namespace, error) {
	rows, err := d.rows(ctx)
	if err != nil {
		return nil, err
	}
	return d.goingWithout(rows, rowsOf(job.Retired, rows), target), nil
}

func (d *Dropping) MakeWay(
	ctx context.Context,
	job downloadjob.Job,
	target domain.Arrow,
	added []domain.Namespace,
) error {
	retired, err := d.retiredBy(ctx, job, target)
	if err == nil {
		err = d.markEach(ctx, retired)
	}
	if err != nil {
		return fmt.Errorf("mark what %s needs no longer: %w", job.SwitchTo, err)
	}
	return d.Yield(ctx, job.Namespace, retired, added)
}

func (d *Dropping) GiveBack(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Arrow,
	added []domain.Namespace,
) error {
	needed, err := d.NeededBefore(ctx, ns)
	if err != nil {
		return err
	}
	aside, err := d.InstalledVersions(ctx, added)
	if err != nil {
		return err
	}
	target.Namespace = ns
	return d.Restore(ctx, target, manifest.Fetched{Needs: needed, Aside: aside})
}
