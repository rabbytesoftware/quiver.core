package dropping

import (
	"context"
	"errors"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (d *Dropping) Restore(
	ctx context.Context,
	replaced domain.Arrow,
	installed manifest.Fetched,
) error {
	rows, err := d.rows(ctx)
	if err != nil {
		return err
	}
	rows = newestFirst(rows)
	fresh := without(d.neededBy(replaced, rows), installed.Needs)
	failures := []error{d.yieldAgain(ctx, among(rows, fresh))}
	for _, row := range among(rows, installed.Needs) {
		failures = append(failures, d.takeBack(ctx, row, []domain.Namespace{replaced.Namespace}))
	}
	for _, row := range among(rows, without(slices.Concat(fresh, installed.Aside), installed.Needs)) {
		failures = append(failures, d.leaveAsBefore(ctx, row))
	}
	return errors.Join(failures...)
}

func without(
	all []domain.Namespace,
	some []domain.Namespace,
) []domain.Namespace {
	return slices.DeleteFunc(slices.Clone(all), func(ns domain.Namespace) bool { return slices.Contains(some, ns) })
}

func among(
	rows []domain.Arrow,
	named []domain.Namespace,
) []domain.Arrow {
	return slices.DeleteFunc(slices.Clone(rows), func(row domain.Arrow) bool { return !slices.Contains(named, row.Namespace) })
}

func (d *Dropping) yieldAgain(
	ctx context.Context,
	fresh []domain.Arrow,
) error {
	failures := []error{}
	for _, row := range fresh {
		if row.InstalledAt.IsZero() {
			continue
		}
		failures = append(failures, d.Names.YieldNames(ctx, row.Namespace))
	}
	return errors.Join(failures...)
}

func (d *Dropping) leaveAsBefore(
	ctx context.Context,
	row domain.Arrow,
) error {
	if row.Dropped && row.InstalledAt.IsZero() {
		return d.Library.MarkNeeded(ctx, row.Namespace)
	}
	return d.offer(ctx, row.Namespace)
}
