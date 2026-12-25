package dropping

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dropping struct {
	Sources

	platform domain.OS
	isArmed  atomic.Bool
	working  sync.RWMutex
	turns    turn.Turn[domain.Namespace]
	onArmed  func()
}

func New(
	sources Sources,
	platform domain.OS,
) *Dropping {
	d := &Dropping{Sources: sources, platform: platform, turns: turn.New[domain.Namespace](), onArmed: func() {}}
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

func (d *Dropping) TakeTurns(
	ctx context.Context,
	lost []domain.Namespace,
) (done func(), err error) {
	rows, err := d.resolved(ctx, lost)
	if err != nil {
		return nil, err
	}
	taken, err := d.takeEach(ctx, slices.Sorted(slices.Values(rows)))
	if err != nil {
		giveBack(taken)
		return nil, err
	}
	return func() { giveBack(taken) }, nil
}

func (d *Dropping) takeEach(
	ctx context.Context,
	rows []domain.Namespace,
) (taken []func(), err error) {
	for _, ns := range rows {
		one, err := d.turns.Take(ctx, ns)
		if err != nil {
			return taken, fmt.Errorf("wait for another update that drops %s: %w", ns, err)
		}
		taken = append(taken, one)
	}
	return taken, nil
}

func giveBack(
	taken []func(),
) {
	for _, done := range taken {
		done()
	}
}

func (d *Dropping) Mark(
	ctx context.Context,
	lost []domain.Namespace,
	kept *domain.Arrow,
) (dropped []domain.Namespace, err error) {
	rows, err := d.resolved(ctx, lost)
	if err != nil {
		return nil, err
	}
	for _, ns := range rows {
		if kept.Targets[d.platform].Needs(ns) {
			continue
		}
		if err := d.Library.MarkDropped(ctx, ns); err != nil {
			return dropped, fmt.Errorf("drop %s: %w", ns, err)
		}
		dropped = append(dropped, ns)
	}
	return dropped, nil
}

func (d *Dropping) resolved(
	ctx context.Context,
	declared []domain.Namespace,
) (rows []domain.Namespace, err error) {
	for _, one := range declared {
		ns, err := d.Rows.ResolveCatalogued(ctx, one)
		if errors.Is(err, apperrors.ErrNotFound) || slices.Contains(rows, ns) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("find what an update drops: %w", err)
		}
		rows = append(rows, ns)
	}
	return rows, nil
}

func (d *Dropping) Yield(
	ctx context.Context,
	dropped []domain.Namespace,
) error {
	for _, ns := range dropped {
		if err := d.yield(ctx, ns); err != nil {
			return fmt.Errorf("make way for what replaces %s: %w", ns, err)
		}
	}
	return nil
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
	target *domain.Arrow,
) error {
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	for _, ns := range d.neededBy(*target, rows) {
		if err := d.keep(ctx, ns, nil); err != nil {
			return fmt.Errorf("let %s take the place of what is dropped: %w", ns, err)
		}
	}
	return nil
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
	installed domain.Arrow,
) error {
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	needs := installed.Targets[d.platform]
	takers := append([]domain.Namespace{replaced.Namespace}, d.neededBy(replaced, rows)...)
	takers = slices.DeleteFunc(takers, needs.Needs)
	failures := []error{}
	for _, row := range rows {
		if !needs.Needs(row.Namespace) {
			continue
		}
		failures = append(failures, d.takeBack(ctx, row, takers))
	}
	return errors.Join(failures...)
}

func (d *Dropping) takeBack(
	ctx context.Context,
	row models.VersionView,
	from []domain.Namespace,
) error {
	if err := d.keep(ctx, row.Namespace, from); err != nil {
		return err
	}
	if !row.Metadata.Dropped {
		return nil
	}
	return d.Library.MarkNeeded(ctx, row.Namespace)
}

func (d *Dropping) neededBy(
	arrow domain.Arrow,
	rows []models.VersionView,
) (needed []domain.Namespace) {
	pending := []models.VersionView{{Namespace: arrow.Namespace, Metadata: arrow}}
	for len(pending) > 0 {
		found := d.namedBy(pending[0].Metadata, rows, needed)
		pending = append(pending[1:], found...)
		needed = append(needed, namespacesOf(found)...)
	}
	return needed
}

func namespacesOf(
	rows []models.VersionView,
) []domain.Namespace {
	namespaces := make([]domain.Namespace, len(rows))
	for i, row := range rows {
		namespaces[i] = row.Namespace
	}
	return namespaces
}

func (d *Dropping) namedBy(
	arrow domain.Arrow,
	rows []models.VersionView,
	known []domain.Namespace,
) (named []models.VersionView) {
	for _, row := range rows {
		if slices.Contains(known, row.Namespace) || !arrow.Targets[d.platform].Needs(row.Namespace) {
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
) ([]models.VersionView, error) {
	arrows, err := d.Library.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("look for what an update dropped: %w", err)
	}
	return models.VersionsOf(arrows), nil
}
