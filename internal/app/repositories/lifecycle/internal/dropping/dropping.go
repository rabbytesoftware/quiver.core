package dropping

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dropping struct {
	Sources

	platform domain.OS
	isArmed  atomic.Bool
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

func (d *Dropping) Mark(
	ctx context.Context,
	lost []domain.Namespace,
	target *domain.Arrow,
) (dropped []domain.Namespace, err error) {
	for _, declared := range lost {
		ns, isLost, err := d.mark(ctx, declared, target)
		if err != nil {
			return dropped, fmt.Errorf("drop %s: %w", declared, err)
		}
		if !isLost {
			continue
		}
		dropped = append(dropped, ns)
	}
	return dropped, nil
}

func (d *Dropping) mark(
	ctx context.Context,
	declared domain.Namespace,
	target *domain.Arrow,
) (ns domain.Namespace, isLost bool, err error) {
	ns, err = d.Rows.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return "", false, nil
	}
	if err != nil || target.Targets[d.platform].Needs(ns) {
		return ns, false, err
	}
	return ns, true, d.Library.MarkDropped(ctx, ns)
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
	return d.Runtime.YieldNames(ctx, ns)
}

func (d *Dropping) Restore(
	ctx context.Context,
	parent domain.Namespace,
	installed *domain.Arrow,
) error {
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	failures := []error{}
	for _, row := range rows {
		if !installed.Targets[d.platform].Needs(row.Namespace) {
			continue
		}
		failures = append(failures, d.Runtime.RegainNames(ctx, row.Namespace, append(siblingsOf(rows, row.Namespace), parent)))
	}
	return errors.Join(failures...)
}

func siblingsOf(
	rows []models.VersionView,
	ns domain.Namespace,
) (siblings []domain.Namespace) {
	for _, row := range rows {
		if row.Namespace == ns || row.Namespace.BareNamespace() != ns.BareNamespace() {
			continue
		}
		siblings = append(siblings, row.Namespace)
	}
	return siblings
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
