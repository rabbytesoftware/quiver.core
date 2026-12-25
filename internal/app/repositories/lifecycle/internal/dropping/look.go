package dropping

import (
	"context"
	"errors"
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
	if !d.isArmed.Load() {
		return nil
	}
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
		d.lookAt(ctx, row)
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
) {
	settle := d.keep
	if row.Metadata.Dropped {
		settle = d.letGo
	}
	if err := settle(ctx, row.Namespace); err != nil {
		slog.InfoContext(ctx, "let go of what an update dropped: looked at again at the next start", "ns", row.Namespace, "err", err)
	}
}

func (d *Dropping) keep(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if !d.isHere(ctx, ns) {
		return nil
	}
	return d.Runtime.RegainNames(ctx, ns, nil)
}

func (d *Dropping) letGo(
	ctx context.Context,
	ns domain.Namespace,
) error {
	dropped, err := d.isDropped(ctx, ns)
	if err != nil {
		return err
	}
	if !dropped {
		return errors.Join(d.keep(ctx, ns), d.Library.MarkNeeded(ctx, ns))
	}
	state, err := d.Runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("state of %s: %w", ns, err)
	}
	if !state.IsInstalled() {
		return nil
	}
	stillDropped := func(ctx context.Context) (bool, error) { return d.stillDropped(ctx, ns) }
	return d.Removal.Retire(ctx, ns, state, stillDropped)
}

func (d *Dropping) stillDropped(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	dropped, err := d.isDropped(ctx, ns)
	if err == nil && !dropped {
		d.Arm()
	}
	return dropped, err
}
