package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Arrow interface {
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
}

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	BeginExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	BeginStop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ListenEnded(
		ctx context.Context,
		ns domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error)
}

type Graph interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}

func Run(
	ctx context.Context,
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	ns domain.Namespace,
	vars map[string]string,
) error {
	ns, err := arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("execute: %w", err)
	}
	state, err := runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("execute: get state: %w", err)
	}
	canRun := state == domain.ArrowStateReady || state == domain.ArrowStateOutdated
	if !canRun {
		return runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
	}

	started, err := startAll(ctx, arrow, runtime, graph, ns)
	if err == nil {
		err = runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
	}
	if err != nil {
		stopUnneeded(context.WithoutCancel(ctx), runtime, graph, started)
	}
	return err
}

func StopUnneeded(
	ctx context.Context,
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	ended domainRuntime.ArrowRuntime,
) {
	if !isRunOver(ended) {
		return
	}
	services, err := servicesOf(ctx, arrow, graph, ended.Ref)
	if err != nil {
		slog.WarnContext(ctx, "services: what an ended run needed can't be told", "ns", ended.Ref, "err", err)
		return
	}
	stopUnneeded(ctx, runtime, graph, services)
}

func isRunOver(
	ended domainRuntime.ArrowRuntime,
) bool {
	if ended.LastReturn == nil || ended.State == domain.ArrowStateRunning {
		return false
	}
	method := ended.LastReturn.Method
	return method == domain.MethodStop || method == domain.MethodExecute
}

func servicesOf(
	ctx context.Context,
	arrow Arrow,
	graph Graph,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	plan, err := graph.Resolve(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("resolve services: %w", err)
	}

	services := make([]domain.Namespace, 0, len(plan))
	for _, entry := range plan {
		if entry.Type != domain.ServiceDep {
			continue
		}
		service, err := arrow.ResolveCatalogued(ctx, entry.Namespace)
		if err != nil {
			return nil, fmt.Errorf("resolve service %s: %w", entry.Namespace, err)
		}
		services = append(services, service)
	}
	return services, nil
}

func startAll(
	ctx context.Context,
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	ns domain.Namespace,
) (started []domain.Namespace, err error) {
	services, err := servicesOf(ctx, arrow, graph, ns)
	if err != nil {
		return nil, fmt.Errorf("execute: %w", err)
	}

	for _, service := range services {
		began, err := start(ctx, runtime, service)
		if err != nil {
			return started, fmt.Errorf("execute: start service: %w", apperrors.NewAffectedArrows(err, []domain.Namespace{service}))
		}
		if began {
			started = append(started, service)
		}
	}
	return started, nil
}

func start(
	ctx context.Context,
	runtime Runtime,
	service domain.Namespace,
) (bool, error) {
	state, err := stateAfterAStop(ctx, runtime, service)
	if err != nil {
		return false, err
	}
	if isUp(state) {
		return false, nil
	}

	refused := runtime.BeginExecution(ctx, service, domain.MethodExecute, nil)
	if !errors.Is(refused, apperrors.ErrStateViolation) {
		return refused == nil, refused
	}
	state, err = runtime.GetState(ctx, service)
	if err != nil {
		return false, err
	}
	if isUp(state) {
		return false, nil
	}
	return false, apperrors.NewStateViolation("start service "+service.String(), string(state))
}

func stateAfterAStop(
	ctx context.Context,
	runtime Runtime,
	service domain.Namespace,
) (domain.ArrowState, error) {
	ended, unsubscribe, err := runtime.ListenEnded(ctx, service)
	if err != nil {
		return "", fmt.Errorf("listen: %w", err)
	}
	defer unsubscribe()

	state, err := runtime.GetState(ctx, service)
	if err != nil {
		return "", fmt.Errorf("get state: %w", err)
	}
	if state != domain.ArrowStateStopping {
		return state, nil
	}
	select {
	case stopped := <-ended:
		return stopped.State, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func isUp(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateRunning || state == domain.ArrowStateDetached
}

func stopUnneeded(
	ctx context.Context,
	runtime Runtime,
	graph Graph,
	services []domain.Namespace,
) {
	for _, service := range services {
		state, err := runtime.GetState(ctx, service)
		if err != nil || state != domain.ArrowStateRunning || isNeeded(ctx, runtime, graph, service) {
			continue
		}
		if err := runtime.BeginStop(ctx, service); err != nil {
			slog.WarnContext(ctx, "services: stop an unneeded service", "ns", service, "err", err)
		}
	}
}

func isNeeded(
	ctx context.Context,
	runtime Runtime,
	graph Graph,
	service domain.Namespace,
) bool {
	seen := map[domain.Namespace]bool{service: true}
	toAsk := []domain.Namespace{service}
	for len(toAsk) > 0 {
		dependents, err := graph.GetDependents(ctx, toAsk[0])
		if err != nil {
			slog.WarnContext(ctx, "services: who needs a service can't be told", "ns", service, "err", err)
			return true
		}
		unseen := slices.DeleteFunc(slices.Clone(dependents), func(ns domain.Namespace) bool { return seen[ns] })
		if slices.ContainsFunc(unseen, func(ns domain.Namespace) bool { return mayRun(ctx, runtime, ns) }) {
			return true
		}
		for _, ns := range unseen {
			seen[ns] = true
		}
		toAsk = append(toAsk[1:], unseen...)
	}
	return false
}

func mayRun(
	ctx context.Context,
	runtime Runtime,
	ns domain.Namespace,
) bool {
	state, err := runtime.GetState(ctx, ns)
	return err != nil || isUp(state) || state == domain.ArrowStateStopping
}
