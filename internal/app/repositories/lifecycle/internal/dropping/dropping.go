package dropping

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

func (d *Dropping) Arm() {
	d.isArmed.Store(true)
	d.onArmed()
}

func (d *Dropping) HoldLook() (release func()) {
	d.working.RLock()
	return d.working.RUnlock
}

func (d *Dropping) Mark(
	ctx context.Context,
	lost []domain.Namespace,
	target *domain.Arrow,
) (dropped []domain.Namespace, err error) {
	rows, err := d.rows(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if !isAnyOf(lost, row.Namespace) || row.Metadata.UserInstalled || target.Targets[d.platform].Needs(row.Namespace) {
			continue
		}
		if err := d.Library.MarkDropped(ctx, row.Namespace); err != nil {
			return dropped, fmt.Errorf("drop %s: %w", row.Namespace, err)
		}
		dropped = append(dropped, row.Namespace)
	}
	return dropped, nil
}

func isAnyOf(
	declared []domain.Namespace,
	ns domain.Namespace,
) bool {
	return slices.ContainsFunc(declared, func(one domain.Namespace) bool { return domain.DependencyEdge{Namespace: one}.Means(ns) })
}

func (d *Dropping) Yield(
	ctx context.Context,
	dropped []domain.Namespace,
	target *domain.Arrow,
) error {
	for _, ns := range dropped {
		if err := d.yield(ctx, ns); err != nil {
			return fmt.Errorf("make way for what replaces %s: %w", ns, err)
		}
	}
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if !target.Targets[d.platform].Needs(row.Namespace) {
			continue
		}
		if err := d.keep(ctx, row.Namespace); err != nil {
			return fmt.Errorf("let %s take the place of what is dropped: %w", row.Namespace, err)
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

func (d *Dropping) keep(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if !d.isHere(ctx, ns) {
		return nil
	}
	return d.Names.RegainNames(ctx, ns, nil)
}

func (d *Dropping) Restore(
	ctx context.Context,
	installed *domain.Arrow,
) error {
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	failures := []error{}
	for _, row := range rows {
		if !row.Metadata.Dropped || !installed.Targets[d.platform].Needs(row.Namespace) {
			continue
		}
		failures = append(failures, d.Names.RegainNames(ctx, row.Namespace, othersIn(rows, row.Namespace)), d.Library.MarkNeeded(ctx, row.Namespace))
	}
	return errors.Join(failures...)
}

func othersIn(
	rows []models.VersionView,
	ns domain.Namespace,
) []domain.Namespace {
	others := make([]domain.Namespace, 0, len(rows))
	for _, row := range rows {
		if row.Namespace == ns {
			continue
		}
		others = append(others, row.Namespace)
	}
	return others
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
	wanted, err := d.Keeping.IsWanted(ctx, *arrow)
	if err != nil || wanted {
		return false, err
	}
	named, err := d.isNamed(ctx, ns)
	return err == nil && !named, err
}

func (d *Dropping) isNamed(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	dependents, err := d.Needs.GetDependents(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("who needs %s: %w", ns, err)
	}
	rows, err := d.rows(ctx)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if !row.Metadata.Targets[d.platform].Needs(ns) {
			continue
		}
		dependents = append(dependents, row.Namespace)
	}
	return slices.ContainsFunc(dependents, func(dependent domain.Namespace) bool { return d.isHere(ctx, dependent) }), nil
}

func (d *Dropping) isHere(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	state, err := d.Runtime.GetState(ctx, ns)
	return err != nil || state.IsInstalled() || state == domain.ArrowStateInstalling
}

func (d *Dropping) rows(
	ctx context.Context,
) (rows []models.VersionView, err error) {
	arrows, err := d.Library.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("look for what an update dropped: %w", err)
	}
	for _, arrow := range arrows {
		rows = append(rows, arrow.Versions...)
	}
	return rows, nil
}
