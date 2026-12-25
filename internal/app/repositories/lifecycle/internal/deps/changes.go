package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) Compare(
	ctx context.Context,
	pending domainRuntime.DepSyncInfo,
	current *domain.Arrow,
	target *domain.Arrow,
) (added, retired []domain.Namespace, err error) {
	declared := d.graph.Declared(target)
	namesItself := func(name domain.Namespace) bool { return name.Names(current.Namespace) || name.Names(target.Namespace) }
	if slices.ContainsFunc(declared, namesItself) {
		return nil, nil, fmt.Errorf("%s depends on itself: %w", target.Namespace, apperrors.ErrInvalidManifest)
	}
	added, dropped, err := d.changeOf(ctx, pending, current, target)
	if err != nil {
		return nil, nil, err
	}
	isAnswered := func(name domain.Namespace) bool { return isNamedByAny(name, declared) }
	return added, slices.DeleteFunc(joined(dropped, pending.KeptDeps), isAnswered), nil
}

func isNamedByAny(
	row domain.Namespace,
	names []domain.Namespace,
) bool {
	return slices.ContainsFunc(names, func(name domain.Namespace) bool { return name.Names(row) })
}

func (d *deps) OrdersToUpdate(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target *domain.Arrow,
) ([]domainRuntime.RunOrder, error) {
	added, _, err := d.changeOf(ctx, domainRuntime.DepSyncInfo{}, current, target)
	if err != nil {
		return nil, err
	}
	return d.OrdersOf(ctx, job, added)
}

func (d *deps) changeOf(
	ctx context.Context,
	pending domainRuntime.DepSyncInfo,
	current *domain.Arrow,
	target *domain.Arrow,
) (added, dropped []domain.Namespace, err error) {
	diff := d.graph.DiffDeps(current, target)
	met, err := d.metBy(ctx, diff)
	if err != nil {
		return nil, nil, err
	}
	declared := d.graph.Declared(target)
	needsNothing := func(name domain.Namespace) bool {
		return !slices.Contains(declared, name) || slices.Contains(met, name)
	}
	isDeclared := func(name domain.Namespace) bool { return slices.Contains(declared, name) }
	added = slices.DeleteFunc(joined(pending.AddedDeps, diff.Added), needsNothing)
	return added, slices.DeleteFunc(joined(pending.AddedDeps, pending.RemovedDeps, diff.Removed), isDeclared), nil
}

func (d *deps) metBy(
	ctx context.Context,
	diff models.DepDiff,
) (met []domain.Namespace, err error) {
	for _, changed := range diff.Constrained {
		isMet, err := d.isMet(ctx, changed)
		if err != nil {
			return nil, err
		}
		if !isMet {
			continue
		}
		met = append(met, changed.Namespace)
	}
	return met, nil
}

func (d *deps) isMet(
	ctx context.Context,
	changed models.ConstrainedDep,
) (bool, error) {
	if changed.NewConstraint != "" {
		return false, nil
	}
	_, err := d.arrow.ResolveCatalogued(ctx, changed.Namespace)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func joined(
	lists ...[]domain.Namespace,
) []domain.Namespace {
	names := slices.Concat(lists...)
	slices.Sort(names)
	return slices.Compact(names)
}
