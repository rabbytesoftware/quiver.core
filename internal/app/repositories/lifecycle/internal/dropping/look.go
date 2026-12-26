package dropping

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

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
	waiting, isSettled, err := d.waitingAlone(ctx)
	if err != nil || !isSettled {
		return err
	}
	d.isArmed.Store(false)
	rows, err := d.rows(ctx)
	if err != nil {
		d.isArmed.Store(true)
		return err
	}
	if len(waiting) > 0 {
		d.letGoBeside(ctx, waiting, rows)
		return nil
	}
	for _, row := range newestFirst(rows) {
		d.lookAt(ctx, row, rows)
	}
	return nil
}

func (d *Dropping) waitingAlone(
	ctx context.Context,
) (waiting []downloadjob.Job, isSettled bool, err error) {
	queue, err := d.Queue.Queue(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("look for what an update dropped: %w", err)
	}
	waiting = slices.DeleteFunc(slices.Clone(queue.Jobs), func(job downloadjob.Job) bool {
		return job.Stage != downloadjob.StageInstalling
	})
	isHalfDone := slices.ContainsFunc(waiting, func(job downloadjob.Job) bool { return job.WaitingFor == "" })
	if isHalfDone {
		return nil, false, nil
	}
	rows, err := d.rows(ctx)
	return waiting, err == nil && d.isEveryManifestBack(rows), err
}

func (d *Dropping) isEveryManifestBack(
	rows []domain.Arrow,
) bool {
	unrestored := d.Manifests.Unrestored()
	return !slices.ContainsFunc(rows, func(row domain.Arrow) bool {
		return slices.Contains(unrestored, row.Namespace) && d.Manifests.Installed(row.Namespace, releaseOf(row)) != nil
	})
}

func (d *Dropping) lookAt(
	ctx context.Context,
	row domain.Arrow,
	rows []domain.Arrow,
) {
	noteLeft(ctx, row.Namespace, d.settle(ctx, row, rows))
}

func noteLeft(
	ctx context.Context,
	ns domain.Namespace,
	reason error,
) {
	if reason == nil {
		return
	}
	slog.InfoContext(ctx, "let go of what an update dropped: looked at again later", "ns", ns, "err", reason)
}

func (d *Dropping) settle(
	ctx context.Context,
	row domain.Arrow,
	rows []domain.Arrow,
) error {
	goes, err := d.letGoIfDropped(ctx, row.Namespace)
	if err != nil || goes {
		return err
	}
	return d.takeBack(ctx, row, d.takersFrom(rows, row.Namespace))
}

func (d *Dropping) letGoIfDropped(
	ctx context.Context,
	ns domain.Namespace,
) (goes bool, err error) {
	isDropped := func(ctx context.Context) (bool, error) { return d.isDropped(ctx, ns, "") }
	goes, err = isDropped(ctx)
	if err != nil || !goes {
		return false, err
	}
	return true, d.letGo(ctx, ns, isDropped)
}

func (d *Dropping) takersFrom(
	rows []domain.Arrow,
	ns domain.Namespace,
) (from []domain.Namespace) {
	for _, row := range rows {
		if row.Namespace == ns || !row.Dropped && !row.Targets[d.platform].Allows(ns) {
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
