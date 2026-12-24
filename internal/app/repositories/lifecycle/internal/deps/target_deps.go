package deps

import (
	"context"
	"errors"
	"fmt"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type TargetDeps interface {
	Compare(
		current *domain.Arrow,
		target *domain.Arrow,
	) (TargetChange, error)
	Retire(
		ctx context.Context,
		names []domain.Namespace,
	) ([]domain.Namespace, error)
}

type targetDeps struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
}

func NewTargetDeps(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
) TargetDeps {
	return &targetDeps{arrow: arrow, runtime: runtime, graph: graph}
}

func (t *targetDeps) Compare(
	current *domain.Arrow,
	target *domain.Arrow,
) (TargetChange, error) {
	for _, dep := range t.graph.Declared(target) {
		if namesRow(dep, current.Namespace) || namesRow(dep, target.Namespace) {
			return TargetChange{}, fmt.Errorf("%s depends on itself: %w", target.Namespace, apperrors.ErrInvalidManifest)
		}
	}
	diff := t.graph.DiffDeps(current, target)
	return TargetChange{Added: diff.Added, Retired: diff.Removed}, nil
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
	names []domain.Namespace,
) (left []domain.Namespace, err error) {
	failures := make([]error, 0, len(names))
	left = make([]domain.Namespace, 0, len(names))
	for _, name := range names {
		if err := t.retire(ctx, name); err != nil {
			failures = append(failures, fmt.Errorf("retire %s: %w", name, err))
			left = append(left, name)
		}
	}
	return left, errors.Join(failures...)
}

func (t *targetDeps) retire(
	ctx context.Context,
	declared domain.Namespace,
) error {
	rows, err := t.rowsOf(ctx, declared)
	if err != nil {
		return err
	}
	failures := make([]error, 0, len(rows))
	for _, row := range rows {
		failures = append(failures, t.retireRow(ctx, row))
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

func (t *targetDeps) retireRow(
	ctx context.Context,
	ns domain.Namespace,
) error {
	unneeded, err := t.isUnneeded(ctx, ns)
	if err != nil || !unneeded {
		return err
	}
	return t.takeAway(ctx, ns)
}

func (t *targetDeps) isUnneeded(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	row, err := t.arrow.Get(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if row == nil || row.UserInstalled {
		return false, nil
	}
	dependents, err := t.graph.GetDependents(ctx, ns)
	return len(dependents) == 0, err
}

func (t *targetDeps) takeAway(
	ctx context.Context,
	ns domain.Namespace,
) error {
	state, err := t.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	switch state {
	case domain.ArrowStateReady, domain.ArrowStateOutdated:
		return t.runtime.BeginUninstall(ctx, ns, nil)
	case domain.ArrowStateRunning:
		return t.runtime.BeginStop(ctx, ns)
	case domain.ArrowStateInstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateDraining,
		domain.ArrowStateDetached:
		return apperrors.NewStateViolation("retire", string(state))
	case domain.ArrowStateAbsent,
		domain.ArrowStateStopping,
		domain.ArrowStateUninstalling,
		domain.ArrowStateRemoved:
	}
	return nil
}
