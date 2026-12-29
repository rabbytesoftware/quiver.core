package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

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
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}

type Services interface {
	Run(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	StopUnneeded(
		ctx context.Context,
		ended domainRuntime.ArrowRuntime,
	)
}

type services struct {
	arrow    Arrow
	runtime  Runtime
	graph    Graph
	mu       sync.Mutex
	starting []domain.Namespace
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
) Services {
	return &services{arrow: arrow, runtime: runtime, graph: graph}
}

func (s *services) Run(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	ns, err := s.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("execute: %w", err)
	}
	state, err := s.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("execute: get state: %w", err)
	}
	canRun := state == domain.ArrowStateReady || state == domain.ArrowStateOutdated
	if !canRun {
		return s.runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
	}

	services, err := s.servicesOf(ctx, ns)
	if err != nil {
		return fmt.Errorf("execute: %w", err)
	}
	if err := s.startWithServices(ctx, ns, services, vars); err != nil {
		s.stopUnneeded(context.WithoutCancel(ctx), services)
		return err
	}
	return nil
}

func (s *services) startWithServices(
	ctx context.Context,
	ns domain.Namespace,
	services []domain.Namespace,
	vars map[string]string,
) error {
	defer s.markStarting(ns)()

	for _, service := range services {
		if err := s.start(ctx, service); err != nil {
			return fmt.Errorf("execute: start service: %w", apperrors.NewAffectedArrows(err, []domain.Namespace{service}))
		}
	}
	return s.runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
}

func (s *services) markStarting(
	ns domain.Namespace,
) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting = append(s.starting, ns)

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		marked := slices.Index(s.starting, ns)
		s.starting = slices.Delete(s.starting, marked, marked+1)
	}
}

func (s *services) StopUnneeded(
	ctx context.Context,
	ended domainRuntime.ArrowRuntime,
) {
	if !isRunOver(ended) {
		return
	}
	services, err := s.servicesOf(ctx, ended.Ref)
	if err != nil {
		slog.WarnContext(ctx, "services: what an ended run needed can't be told", "ns", ended.Ref, "err", err)
		return
	}
	s.stopUnneeded(ctx, services)
}

func isRunOver(
	ended domainRuntime.ArrowRuntime,
) bool {
	if ended.LastReturn == nil || ended.State == domain.ArrowStateRunning {
		return false
	}
	withoutServices := []string{domain.MethodInstall, domain.MethodUpdate, domain.MethodUninstall}
	return !slices.Contains(withoutServices, ended.LastReturn.Method)
}

func (s *services) servicesOf(
	ctx context.Context,
	ns domain.Namespace,
) (services []domain.Namespace, err error) {
	plan, err := s.graph.Resolve(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("resolve services: %w", err)
	}
	for _, entry := range plan {
		if entry.Type != domain.ServiceDep {
			continue
		}
		service, err := s.arrow.ResolveCatalogued(ctx, entry.Namespace)
		if err != nil {
			return nil, fmt.Errorf("resolve service %s: %w", entry.Namespace, err)
		}
		services = append(services, service)
	}
	return services, nil
}

func (s *services) start(
	ctx context.Context,
	service domain.Namespace,
) error {
	state, err := s.stateAfterAStop(ctx, service)
	if err != nil || isUp(state) {
		return err
	}

	refused := s.runtime.BeginExecution(ctx, service, domain.MethodExecute, nil)
	if !errors.Is(refused, apperrors.ErrStateViolation) {
		return refused
	}
	state, err = s.runtime.GetState(ctx, service)
	if err != nil || isUp(state) {
		return err
	}
	return apperrors.NewStateViolation("start service "+service.String(), string(state))
}

func (s *services) stateAfterAStop(
	ctx context.Context,
	service domain.Namespace,
) (domain.ArrowState, error) {
	ended, unsubscribe, err := s.runtime.ListenEnded(ctx, service)
	if err != nil {
		return "", fmt.Errorf("listen: %w", err)
	}
	defer unsubscribe()

	state, err := s.runtime.GetState(ctx, service)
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

func (s *services) stopUnneeded(
	ctx context.Context,
	services []domain.Namespace,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, service := range services {
		state, err := s.runtime.GetState(ctx, service)
		if err != nil || !isUp(state) || s.isNeeded(ctx, service) {
			continue
		}
		if err := s.runtime.BeginStop(ctx, service); err != nil {
			slog.WarnContext(ctx, "services: stop an unneeded service", "ns", service, "err", err)
		}
	}
}

func (s *services) isNeeded(
	ctx context.Context,
	service domain.Namespace,
) bool {
	needing := []domain.Namespace{service}
	for asked := 0; asked < len(needing); asked++ {
		dependents, err := s.dependentsOf(ctx, needing[asked])
		if err != nil {
			slog.WarnContext(ctx, "services: who needs a service can't be told", "ns", service, "err", err)
			return true
		}
		unseen := slices.DeleteFunc(slices.Clone(dependents), func(ns domain.Namespace) bool { return slices.Contains(needing, ns) })
		if slices.ContainsFunc(unseen, func(ns domain.Namespace) bool { return s.mayRun(ctx, ns) }) {
			return true
		}
		needing = append(needing, unseen...)
	}
	return false
}

func (s *services) dependentsOf(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	dependents, err := s.graph.GetDependents(ctx, ns)
	if err != nil {
		return nil, err
	}
	extensions, err := s.graph.ExtensionsOf(ctx, ns)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(dependents), func(dependent domain.Namespace) bool { return slices.Contains(extensions, dependent) }), nil
}

func (s *services) mayRun(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	state, err := s.runtime.GetState(ctx, ns)
	return err != nil || slices.Contains(s.starting, ns) || isUp(state) || state == domain.ArrowStateStopping
}
