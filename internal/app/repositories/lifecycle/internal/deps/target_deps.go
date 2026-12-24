package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	) error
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
	before := t.graph.Declared(current)
	after := t.graph.Declared(target)
	for _, dep := range after {
		if namesRow(dep, current.Namespace) || namesRow(dep, target.Namespace) {
			return TargetChange{}, fmt.Errorf("%s depends on itself: %w", target.Namespace, apperrors.ErrInvalidManifest)
		}
	}
	return TargetChange{Added: without(after, before), Retired: without(before, after)}, nil
}

func namesRow(
	dep domain.Namespace,
	row domain.Namespace,
) bool {
	return dep.BareNamespace() == row.BareNamespace() &&
		(dep.Ref() == "" || strings.EqualFold(dep.Ref(), row.Ref()))
}

func without(
	names []domain.Namespace,
	others []domain.Namespace,
) []domain.Namespace {
	rest := make([]domain.Namespace, 0, len(names))
	for _, name := range names {
		if slices.Contains(others, name) {
			continue
		}
		rest = append(rest, name)
	}
	return rest
}

func (t *targetDeps) Retire(
	ctx context.Context,
	names []domain.Namespace,
) error {
	failures := make([]error, 0, len(names))
	for _, name := range names {
		failures = append(failures, t.retire(ctx, name))
	}
	return errors.Join(failures...)
}

func (t *targetDeps) retire(
	ctx context.Context,
	declared domain.Namespace,
) error {
	ns, err := t.arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("retire %s: %w", declared, err)
	}
	unneeded, err := t.isUnneeded(ctx, ns)
	if err != nil {
		return fmt.Errorf("retire %s: %w", ns, err)
	}
	if !unneeded {
		return nil
	}
	if err := t.takeAway(ctx, ns); err != nil {
		return fmt.Errorf("retire %s: %w", ns, err)
	}
	return nil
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
	dependents, err := t.graph.VersionDependents(ctx, ns)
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
	case domain.ArrowStateRunning, domain.ArrowStateStopping:
		return t.runtime.BeginStop(ctx, ns)
	case domain.ArrowStateAbsent,
		domain.ArrowStateInstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateDraining,
		domain.ArrowStateDetached,
		domain.ArrowStateUninstalling,
		domain.ArrowStateRemoved:
	}
	return nil
}
