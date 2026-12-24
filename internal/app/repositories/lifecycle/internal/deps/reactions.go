package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) OnRuntimeEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if rt.LastReturn == nil {
		return
	}

	switch rt.LastReturn.Method {
	case domain.MethodStop:
		d.onStopEnded(ctx, rt)
	case domain.MethodUninstall:
		d.onUninstallEnded(ctx, rt)
	case domain.MethodUpdate:
		d.updateEnded(ctx, rt)
	}
}

func (d *deps) onStopEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	plan, err := d.graph.Resolve(ctx, rt.Ref)
	if err != nil {
		return
	}
	unused := d.unusedBesides(rt.Ref)
	for _, service := range servicesOf(plan) {
		d.cascade(ctx, service, unused.stop)
	}
	d.cascade(ctx, rt.Ref, unused.uninstall)
}

func servicesOf(
	plan models.Plan,
) []domain.Namespace {
	services := make([]domain.Namespace, 0, len(plan))
	for _, entry := range plan {
		if entry.Type != domain.ServiceDep {
			continue
		}
		services = append(services, entry.Namespace)
	}
	return services
}

func (d *deps) onUninstallEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	plan, err := d.graph.Resolve(ctx, rt.Ref)
	if err != nil {
		return
	}
	dependencies := pendingOf(&rt).All()
	for _, entry := range plan {
		dependencies = append(dependencies, entry.Namespace)
	}
	unused := d.unusedBesides(rt.Ref)
	for _, name := range joined(dependencies) {
		d.cascade(ctx, name, unused.remove)
	}
}

func (d *deps) cascade(
	ctx context.Context,
	declared domain.Namespace,
	step func(ctx context.Context, row domain.Namespace) error,
) {
	row, err := d.arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return
	}
	if err == nil {
		err = step(ctx, row)
	}
	if err != nil {
		slog.WarnContext(ctx, "cascade: a dependency stays as it is", "ns", declared, "err", err)
	}
}

func (d *deps) unusedBesides(
	ended domain.Namespace,
) *unused {
	return &unused{
		arrow:   d.arrow,
		runtime: d.runtime,
		besides: ended,
		isNeeded: func(ctx context.Context, row domain.Namespace) (bool, error) {
			return d.hasInstalledDependent(ctx, ended, row)
		},
	}
}

func (d *deps) hasInstalledDependent(
	ctx context.Context,
	ended domain.Namespace,
	row domain.Namespace,
) (bool, error) {
	dependents, err := d.graph.GetDependents(ctx, row)
	if err != nil {
		return false, fmt.Errorf("read dependents: %w", err)
	}
	for _, dependent := range dependents {
		if dependent == ended {
			continue
		}
		state, err := d.runtime.GetState(ctx, dependent)
		if err != nil {
			return false, fmt.Errorf("get state of %s: %w", dependent, err)
		}
		if isPresent(state) {
			return true, nil
		}
	}
	return false, nil
}

func isPresent(
	state domain.ArrowState,
) bool {
	return state != "" && state != domain.ArrowStateAbsent && state != domain.ArrowStateRemoved
}
