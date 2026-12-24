package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type TargetDeps interface {
	Compare(
		pending domainRuntime.DepSyncInfo,
		current *domain.Arrow,
		target *domain.Arrow,
	) (added, retired []domain.Namespace, err error)
	Retire(
		ctx context.Context,
		owner domain.Namespace,
		names []domain.Namespace,
		kept []domain.Namespace,
	) ([]domain.Namespace, error)
}

type targetDeps struct {
	arrow    Arrow
	runtime  Runtime
	graph    Graph
	withdraw WithdrawFn
}

func NewTargetDeps(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	withdraw WithdrawFn,
) TargetDeps {
	return &targetDeps{arrow: arrow, runtime: runtime, graph: graph, withdraw: withdraw}
}

func (t *targetDeps) Compare(
	pending domainRuntime.DepSyncInfo,
	current *domain.Arrow,
	target *domain.Arrow,
) (added, retired []domain.Namespace, err error) {
	for _, dep := range t.graph.Declared(target) {
		if namesRow(dep, current.Namespace) || namesRow(dep, target.Namespace) {
			return nil, nil, fmt.Errorf("%s depends on itself: %w", target.Namespace, apperrors.ErrInvalidManifest)
		}
	}
	added, dropped := changeOf(t.graph, pending, current, target)
	return added, joined(dropped, undeclared(pending.KeptDeps, t.graph.Declared(target))), nil
}

func namesRow(
	dep domain.Namespace,
	row domain.Namespace,
) bool {
	return dep.BareNamespace() == row.BareNamespace() &&
		(dep.Ref() == "" || strings.EqualFold(dep.Ref(), row.Ref()))
}

func (t *targetDeps) Retire(
	ctx context.Context,
	owner domain.Namespace,
	names []domain.Namespace,
	kept []domain.Namespace,
) (left []domain.Namespace, err error) {
	declared, err := t.declaredBy(ctx, owner)
	if err != nil {
		return names, fmt.Errorf("retire what %s dropped: %w", owner, err)
	}
	cascade := t.cascadeOf(owner, slices.Concat(declared, kept))
	failures := make([]error, 0, len(names))
	left = make([]domain.Namespace, 0, len(names))
	for _, name := range names {
		err := t.retire(ctx, name, cascade)
		if err == nil {
			continue
		}
		failures = append(failures, fmt.Errorf("retire %s: %w", name, err))
		left = append(left, name)
	}
	return left, errors.Join(failures...)
}

func (t *targetDeps) declaredBy(
	ctx context.Context,
	owner domain.Namespace,
) ([]domain.Namespace, error) {
	arrow, err := t.arrow.Get(ctx, owner)
	if errors.Is(err, apperrors.ErrNotFound) {
		return []domain.Namespace{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read its manifest: %w", err)
	}
	return t.graph.Declared(arrow), nil
}

func (t *targetDeps) cascadeOf(
	owner domain.Namespace,
	staying []domain.Namespace,
) *unneeded {
	return &unneeded{
		arrow:    t.arrow,
		runtime:  t.runtime,
		keepers:  &keepers{arrow: t.arrow, runtime: t.runtime},
		withdraw: t.withdraw,
		besides:  owner,
		isNeeded: func(ctx context.Context, row domain.Namespace) (bool, error) {
			if anyNamesRow(staying, row) {
				return true, nil
			}
			dependents, err := t.graph.GetDependents(ctx, row)
			return len(dependents) > 0, err
		},
	}
}

func anyNamesRow(
	names []domain.Namespace,
	row domain.Namespace,
) bool {
	return slices.ContainsFunc(names, func(name domain.Namespace) bool {
		return namesRow(name, row)
	})
}

func (t *targetDeps) retire(
	ctx context.Context,
	name domain.Namespace,
	cascade *unneeded,
) error {
	rows, err := t.rowsOf(ctx, name)
	if err != nil {
		return err
	}
	failures := make([]error, 0, len(rows))
	for _, row := range rows {
		failures = append(failures, cascade.remove(ctx, row))
	}
	return errors.Join(failures...)
}

func (t *targetDeps) rowsOf(
	ctx context.Context,
	declared domain.Namespace,
) ([]domain.Namespace, error) {
	if declared.Ref() == "" {
		return t.versionsOf(ctx, declared)
	}
	row, err := t.arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return []domain.Namespace{}, nil
	}
	return []domain.Namespace{row}, err
}

func (t *targetDeps) versionsOf(
	ctx context.Context,
	bare domain.Namespace,
) ([]domain.Namespace, error) {
	arrows, err := t.arrow.ListRepository(ctx, bare)
	if err != nil {
		return nil, err
	}
	rows := make([]domain.Namespace, 0, len(arrows))
	for _, arrow := range arrows {
		if arrow.Namespace.BareNamespace() != bare {
			continue
		}
		rows = append(rows, arrow.Namespace)
	}
	return rows, nil
}
