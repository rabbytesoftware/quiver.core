package dropping

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Dropping struct {
	Sources

	platform domain.OS
	isArmed  atomic.Bool
	working  sync.RWMutex
	onArmed  func()
}

func New(
	sources Sources,
	platform domain.OS,
) *Dropping {
	d := &Dropping{Sources: sources, platform: platform, onArmed: func() {}}
	d.isArmed.Store(true)
	return d
}

func (d *Dropping) OnArmed(
	react func(),
) {
	d.onArmed = react
}

func (d *Dropping) Rearm() {
	d.isArmed.Store(true)
}

func (d *Dropping) Arm() {
	d.Rearm()
	d.onArmed()
}

func (d *Dropping) HoldLook() (release func()) {
	d.working.RLock()
	return d.working.RUnlock
}

func (d *Dropping) DroppedBy(
	ctx context.Context,
	job downloadjob.Job,
) ([]domain.Namespace, error) {
	target := d.Manifests.Target(job.Namespace, job.Target)
	if job.Verb != downloadjob.VerbUpdate || target == nil {
		return nil, nil
	}
	return d.droppedFor(ctx, job.Namespace, *target.Arrow)
}

func (d *Dropping) droppedFor(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Arrow,
) (dropped []domain.Namespace, err error) {
	needed, err := d.NeededBefore(ctx, ns)
	if err != nil {
		return nil, err
	}
	rows, err := d.rows(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		stays := row.UserInstalled || target.Targets[d.platform].Allows(row.Namespace)
		if stays || !slices.Contains(needed, row.Namespace) {
			continue
		}
		dropped = append(dropped, row.Namespace)
	}
	return dropped, nil
}

func (d *Dropping) NeededBefore(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	arrow, err := d.Rows.Get(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ns, err)
	}
	kept := d.Manifests.Installed(ns, releaseOf(*arrow))
	if kept != nil {
		return kept.Needs, nil
	}
	rows, err := d.rows(ctx)
	if err != nil {
		return nil, err
	}
	return arrow.Targets[d.platform].StandsFor(rows), nil
}

func releaseOf(
	arrow domain.Arrow,
) domain.Available {
	return domain.Available{Ref: arrow.Resolved.Ref, Commit: arrow.Resolved.Commit}
}

func (d *Dropping) Mark(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Arrow,
) ([]domain.Namespace, error) {
	dropped, err := d.droppedFor(ctx, ns, target)
	if err != nil {
		return nil, err
	}
	for _, row := range dropped {
		if err := d.Library.MarkDropped(ctx, row); err != nil {
			return nil, fmt.Errorf("drop %s: %w", row, err)
		}
	}
	return dropped, nil
}

func (d *Dropping) MarkBrought(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := d.Library.MarkDropped(ctx, ns); err != nil {
		return fmt.Errorf("mark %s until the update is recorded: %w", ns, err)
	}
	return nil
}

func (d *Dropping) Yield(
	ctx context.Context,
	dropped []domain.Namespace,
	gained []domain.Namespace,
) error {
	for _, ns := range dropped {
		if err := d.yield(ctx, ns); err != nil {
			return fmt.Errorf("make way for what replaces %s: %w", ns, err)
		}
	}
	others, err := d.InstalledVersions(ctx, gained)
	if err != nil {
		return err
	}
	for _, ns := range others {
		if err := d.Names.YieldNames(ctx, ns); err != nil {
			return fmt.Errorf("make way for another version of %s: %w", ns, err)
		}
	}
	return nil
}

func (d *Dropping) InstalledVersions(
	ctx context.Context,
	arrows []domain.Namespace,
) (installed []domain.Namespace, err error) {
	rows, err := d.rows(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.InstalledAt.IsZero() || !isVersionOfAny(row.Namespace, arrows) {
			continue
		}
		installed = append(installed, row.Namespace)
	}
	return installed, nil
}

func isVersionOfAny(
	ns domain.Namespace,
	arrows []domain.Namespace,
) bool {
	return slices.ContainsFunc(arrows, func(arrow domain.Namespace) bool { return arrow.BareNamespace() == ns.BareNamespace() })
}

func (d *Dropping) yield(
	ctx context.Context,
	ns domain.Namespace,
) error {
	isDropped, err := d.isDropped(ctx, ns)
	if err != nil || !isDropped {
		return err
	}
	return d.Names.YieldNames(ctx, ns)
}

func (d *Dropping) Return(
	ctx context.Context,
	target domain.Arrow,
) error {
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	for _, ns := range d.neededBy(target, newestFirst(rows)) {
		if err := d.offer(ctx, ns); err != nil {
			return fmt.Errorf("let %s take the place of what is dropped: %w", ns, err)
		}
	}
	return nil
}

func (d *Dropping) offer(
	ctx context.Context,
	ns domain.Namespace,
) error {
	err := d.keep(ctx, ns, nil)
	if errors.Is(err, wizard.ErrNameTaken) {
		slog.InfoContext(ctx, "update: another arrow has a name this one had", "ns", ns, "err", err)
		return nil
	}
	return err
}

func (d *Dropping) keep(
	ctx context.Context,
	ns domain.Namespace,
	from []domain.Namespace,
) error {
	state, err := d.Runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("state of %s: %w", ns, err)
	}
	if !state.IsInstalled() {
		return nil
	}
	return d.Names.RegainNames(ctx, ns, from)
}

func (d *Dropping) Restore(
	ctx context.Context,
	replaced domain.Arrow,
	installed manifest.Fetched,
) error {
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	takers := append([]domain.Namespace{replaced.Namespace}, d.neededBy(replaced, rows)...)
	madeWay := slices.Concat(installed.Needs, installed.Aside)
	takers = slices.DeleteFunc(takers, func(ns domain.Namespace) bool { return slices.Contains(madeWay, ns) })
	failures := []error{}
	for _, row := range newestFirst(rows) {
		failures = append(failures, d.restore(ctx, row, installed, takers))
	}
	return errors.Join(failures...)
}

func (d *Dropping) restore(
	ctx context.Context,
	row domain.Arrow,
	installed manifest.Fetched,
	takers []domain.Namespace,
) error {
	if slices.Contains(installed.Needs, row.Namespace) {
		return d.takeBack(ctx, row, takers)
	}
	if !slices.Contains(installed.Aside, row.Namespace) {
		return nil
	}
	return d.keep(ctx, row.Namespace, takers)
}

func newestFirst(
	rows []domain.Arrow,
) []domain.Arrow {
	return slices.SortedStableFunc(slices.Values(rows), byInstallDescending)
}

func byInstallDescending(
	one domain.Arrow,
	other domain.Arrow,
) int {
	return other.InstalledAt.Compare(one.InstalledAt)
}

func (d *Dropping) takeBack(
	ctx context.Context,
	row domain.Arrow,
	from []domain.Namespace,
) error {
	if err := d.keep(ctx, row.Namespace, from); err != nil {
		return err
	}
	if !row.Dropped {
		return nil
	}
	return d.Library.MarkNeeded(ctx, row.Namespace)
}

func (d *Dropping) neededBy(
	arrow domain.Arrow,
	rows []domain.Arrow,
) (needed []domain.Namespace) {
	pending := []domain.Arrow{arrow}
	for len(pending) > 0 {
		found := d.namedBy(pending[0], rows, needed)
		pending = append(pending[1:], found...)
		needed = append(needed, namespacesOf(found)...)
	}
	return needed
}

func namespacesOf(
	rows []domain.Arrow,
) []domain.Namespace {
	namespaces := make([]domain.Namespace, len(rows))
	for i, row := range rows {
		namespaces[i] = row.Namespace
	}
	return namespaces
}

func (d *Dropping) namedBy(
	arrow domain.Arrow,
	rows []domain.Arrow,
	known []domain.Namespace,
) (named []domain.Arrow) {
	for _, row := range rows {
		if slices.Contains(known, row.Namespace) || !arrow.Targets[d.platform].Allows(row.Namespace) {
			continue
		}
		named = append(named, row)
	}
	return named
}

func (d *Dropping) isDropped(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	arrow, err := d.Rows.Get(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", ns, err)
	}
	if !arrow.Dropped {
		return false, nil
	}
	needed, err := d.Keeping.IsNeeded(ctx, *arrow, "")
	return err == nil && !needed, err
}

func (d *Dropping) rows(
	ctx context.Context,
) ([]domain.Arrow, error) {
	arrows, err := d.Library.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("look for what an update dropped: %w", err)
	}
	return models.VersionsOf(arrows), nil
}
