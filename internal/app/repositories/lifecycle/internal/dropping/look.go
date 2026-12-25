package dropping

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (d *Dropping) Look(
	ctx context.Context,
) error {
	if !d.isArmed.Load() || !d.working.TryLock() {
		return nil
	}
	defer d.working.Unlock()
	isSettled, err := d.isSettled(ctx)
	if err != nil || !isSettled {
		return err
	}
	d.isArmed.Store(false)
	rows, err := d.rows(ctx)
	if err != nil {
		d.isArmed.Store(true)
		return err
	}
	for _, row := range rows {
		d.lookAt(ctx, row, rows)
	}
	return nil
}

func (d *Dropping) isSettled(
	ctx context.Context,
) (bool, error) {
	queue, err := d.Queue.Queue(ctx)
	if err != nil {
		return false, fmt.Errorf("look for what an update dropped: %w", err)
	}
	isHalfDone := slices.ContainsFunc(queue.Jobs, func(job downloadjob.Job) bool {
		return job.Stage == downloadjob.StageInstalling
	})
	if isHalfDone {
		return false, nil
	}
	rows, err := d.rows(ctx)
	return err == nil && d.isEveryManifestBack(rows), err
}

func (d *Dropping) isEveryManifestBack(
	rows []models.VersionView,
) bool {
	unrestored := d.Manifests.Unrestored()
	return !slices.ContainsFunc(rows, func(row models.VersionView) bool {
		installed := domain.Available{Ref: row.Metadata.Resolved.Ref, Commit: row.Metadata.Resolved.Commit}
		return slices.Contains(unrestored, row.Namespace) && d.Manifests.Installed(row.Namespace, installed) != nil
	})
}

func (d *Dropping) lookAt(
	ctx context.Context,
	row models.VersionView,
	rows []models.VersionView,
) {
	if err := d.settle(ctx, row, rows); err != nil {
		slog.InfoContext(ctx, "let go of what an update dropped: looked at again later", "ns", row.Namespace, "err", err)
	}
}

func (d *Dropping) settle(
	ctx context.Context,
	row models.VersionView,
	rows []models.VersionView,
) error {
	isDropped := func(ctx context.Context) (bool, error) { return d.isDropped(ctx, row.Namespace) }
	goes, err := isDropped(ctx)
	if err != nil {
		return err
	}
	if goes {
		return d.letGo(ctx, row.Namespace, isDropped)
	}
	return d.takeBack(ctx, row, d.takersFrom(rows, row.Namespace))
}

func (d *Dropping) takersFrom(
	rows []models.VersionView,
	ns domain.Namespace,
) (from []domain.Namespace) {
	for _, row := range rows {
		if row.Namespace == ns || !row.Metadata.Dropped && !row.Metadata.Targets[d.platform].Needs(ns) {
			continue
		}
		from = append(from, row.Namespace)
	}
	return from
}

func (d *Dropping) letGo(
	ctx context.Context,
	ns domain.Namespace,
	isDropped func(
		ctx context.Context,
	) (bool, error),
) error {
	state, err := d.Runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("state of %s: %w", ns, err)
	}
	if !state.IsInstalled() {
		return nil
	}
	return d.Removal.RetireAtOnce(ctx, ns, state, isDropped)
}
