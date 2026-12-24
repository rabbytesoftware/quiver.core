package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

var errStopping = errors.New("the service is stopping")

func (d *deps) RunWithServices(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	named, err := d.graph.Services(ctx, ns)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if len(named) == 0 {
		return d.runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
	}
	err = d.refuseUnlessStartable(ctx, ns)
	if err != nil {
		return err
	}
	err = d.runtime.CheckExecution(ctx, ns, domain.MethodExecute, vars)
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
	return d.runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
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
	isOnlyBehind := rt.State == domain.ArrowStateOutdated && !rt.NeedsDependencies()
	if rt.State == domain.ArrowStateReady || isOnlyBehind {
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
	err := d.runtime.AwaitStopped(ctx, service)
	if err == nil {
		err = d.beginService(ctx, service)
	}
	if errors.Is(err, errStopping) {
		return d.startService(ctx, service)
	}
	if err != nil {
		return serviceFailed(service, err)
	}
	return nil
}

func (d *deps) beginService(
	ctx context.Context,
	service domain.Namespace,
) error {
	d.deciding.Lock()
	defer d.deciding.Unlock()
	started, err := d.isStarted(ctx, service)
	if err != nil || started {
		return err
	}
	err = d.refuseUnlessStartable(ctx, service)
	if err == nil {
		err = d.runtime.BeginService(ctx, service)
	}
	if !errors.Is(err, apperrors.ErrStateViolation) {
		return err
	}
	return d.unlessChanged(ctx, service, err)
}

func (d *deps) unlessChanged(
	ctx context.Context,
	service domain.Namespace,
	refused error,
) error {
	started, err := d.isStarted(ctx, service)
	if err != nil || started {
		return err
	}
	state, err := d.runtime.GetState(ctx, service)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state == domain.ArrowStateStopping || state == domain.ArrowStateDraining {
		return errStopping
	}
	return refused
}

func (d *deps) isStarted(
	ctx context.Context,
	service domain.Namespace,
) (bool, error) {
	rt, err := d.runtime.GetRuntime(ctx, service)
	if err != nil {
		return false, fmt.Errorf("get runtime: %w", err)
	}
	if rt == nil {
		return false, nil
	}
	runsItself := rt.Execution == nil || rt.Execution.Method == domain.MethodExecute
	return rt.State == domain.ArrowStateDetached || rt.State == domain.ArrowStateRunning && runsItself, nil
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
		return d.needsServices(ctx, dependent)
	})
}

func (d *deps) needsServices(
	ctx context.Context,
	dependent domain.Namespace,
) bool {
	state, err := d.runtime.GetState(ctx, dependent)
	if err != nil {
		slog.WarnContext(ctx, "services: a dependent's state is unreadable, its services are left running", "ns", dependent, "err", err)
		return true
	}
	return state == domain.ArrowStateRunning ||
		state == domain.ArrowStateStopping ||
		state == domain.ArrowStateDraining ||
		state == domain.ArrowStateDetached
}
