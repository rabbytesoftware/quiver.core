package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) RunWithServices(
	ctx context.Context,
	ns domain.Namespace,
	begin func(ctx context.Context) error,
) error {
	named, err := d.graph.Services(ctx, ns)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if len(named) == 0 {
		return begin(ctx)
	}
	err = d.refuseUnlessStartable(ctx, ns)
	if err != nil {
		return err
	}
	services, err := d.servicesOf(ctx, ns)
	if err != nil {
		return err
	}
	defer d.StopUnneeded(context.WithoutCancel(ctx))
	d.hold(services)
	defer d.letGo(services)
	for _, service := range services {
		err = d.startService(ctx, service)
		if err != nil {
			return err
		}
	}
	return begin(ctx)
}

func (d *deps) refuseUnlessStartable(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("run: get runtime: %w", err)
	}
	if rt == nil {
		return apperrors.NewStateViolation("run", string(domain.ArrowStateAbsent))
	}
	if rt.State == domain.ArrowStateReady || rt.State == domain.ArrowStateOutdated && rt.PendingDepSync == nil {
		return nil
	}
	return apperrors.NewStateViolation("run", string(rt.State))
}

func (d *deps) servicesOf(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	visited := map[domain.Namespace]struct{}{ns: {}}
	return d.collectServices(ctx, ns, visited)
}

func (d *deps) collectServices(
	ctx context.Context,
	ns domain.Namespace,
	visited map[domain.Namespace]struct{},
) (ordered []domain.Namespace, err error) {
	named, err := d.graph.Services(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("services: %w", err)
	}
	for _, name := range named {
		found, err := d.collectService(ctx, name, visited)
		if err != nil {
			return nil, err
		}
		ordered = append(ordered, found...)
	}
	return ordered, nil
}

func (d *deps) collectService(
	ctx context.Context,
	name domain.Namespace,
	visited map[domain.Namespace]struct{},
) ([]domain.Namespace, error) {
	service, err := d.arrow.ResolveCatalogued(ctx, name)
	if err != nil {
		return nil, serviceFailed(name, err)
	}
	if _, seen := visited[service]; seen {
		return nil, nil
	}
	visited[service] = struct{}{}
	own, err := d.collectServices(ctx, service, visited)
	if err != nil {
		return nil, err
	}
	return append(own, service), nil
}

func serviceFailed(
	service domain.Namespace,
	cause error,
) error {
	return fmt.Errorf("%w: %w",
		apperrors.NewAffectedArrows(apperrors.ErrServiceFailed, []domain.Namespace{service}), cause)
}

func (d *deps) hold(
	services []domain.Namespace,
) {
	d.deciding.Lock()
	defer d.deciding.Unlock()
	for _, service := range services {
		d.held[service]++
	}
}

func (d *deps) letGo(
	services []domain.Namespace,
) {
	d.deciding.Lock()
	defer d.deciding.Unlock()
	for _, service := range services {
		d.held[service]--
	}
}

func (d *deps) startService(
	ctx context.Context,
	service domain.Namespace,
) error {
	ended, stopListening, err := d.runtime.ListenEnded(ctx, service)
	if err != nil {
		return serviceFailed(service, err)
	}
	defer stopListening()
	busy, err := d.startUnlessBusy(ctx, service)
	if err != nil {
		return serviceFailed(service, err)
	}
	if !busy {
		return nil
	}
	select {
	case <-ended:
		return d.startService(ctx, service)
	case <-ctx.Done():
		return serviceFailed(service, ctx.Err())
	}
}

func (d *deps) startUnlessBusy(
	ctx context.Context,
	service domain.Namespace,
) (busy bool, err error) {
	d.deciding.Lock()
	defer d.deciding.Unlock()
	rt, err := d.runtime.GetRuntime(ctx, service)
	if err != nil {
		return false, fmt.Errorf("get runtime: %w", err)
	}
	if rt == nil {
		return false, apperrors.NewStateViolation("run", string(domain.ArrowStateAbsent))
	}
	if mustEndFirst(*rt) {
		return true, nil
	}
	if rt.State == domain.ArrowStateRunning || rt.State == domain.ArrowStateDetached {
		return false, nil
	}
	err = d.runtime.BeginService(ctx, service)
	if errors.Is(err, apperrors.ErrStateViolation) && d.runsAlready(ctx, service) {
		return false, nil
	}
	return false, err
}

func (d *deps) runsAlready(
	ctx context.Context,
	service domain.Namespace,
) bool {
	state, err := d.runtime.GetState(ctx, service)
	return err == nil && state == domain.ArrowStateRunning
}

func mustEndFirst(
	rt domainRuntime.ArrowRuntime,
) bool {
	switch rt.State {
	case domain.ArrowStateStopping, domain.ArrowStateDraining:
		return true
	case domain.ArrowStateRunning:
		return rt.Execution != nil && rt.Execution.Method != domain.MethodExecute
	default:
		return false
	}
}

func (d *deps) StopUnneeded(
	ctx context.Context,
) {
	d.deciding.Lock()
	defer d.deciding.Unlock()
	running, err := d.runtime.ServiceRuns(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "services: running ones not listed, none is stopped", "err", err)
		return
	}
	for _, service := range running {
		d.stopIfUnneeded(ctx, service)
	}
}

func (d *deps) stopIfUnneeded(
	ctx context.Context,
	service domain.Namespace,
) {
	if d.held[service] > 0 || d.isNeeded(ctx, service) {
		return
	}
	err := d.runtime.BeginStop(ctx, service)
	if err != nil {
		slog.WarnContext(ctx, "services: one that nothing needs was not stopped", "service", service, "err", err)
	}
}

func (d *deps) isNeeded(
	ctx context.Context,
	service domain.Namespace,
) bool {
	dependents, err := d.graph.ServiceDependents(ctx, service)
	if err != nil {
		slog.WarnContext(ctx, "services: dependents unreadable, the service is left running", "service", service, "err", err)
		return true
	}
	return slices.ContainsFunc(dependents, func(dependent domain.Namespace) bool {
		state, err := d.runtime.GetState(ctx, dependent)
		return err != nil || needsServices(state)
	})
}

func needsServices(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateRunning ||
		state == domain.ArrowStateStopping ||
		state == domain.ArrowStateDraining ||
		state == domain.ArrowStateDetached
}
