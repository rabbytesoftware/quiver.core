package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

var errStopping = errors.New("the service is stopping")

type Services interface {
	RunWithServices(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	StopUnneeded(
		ctx context.Context,
	)
	ServicesOf(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}

type services struct {
	arrow    Arrow
	runtime  Runtime
	graph    Graph
	deciding sync.Mutex
	held     map[domain.Namespace]int
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
) Services {
	return &services{arrow: arrow, runtime: runtime, graph: graph, held: map[domain.Namespace]int{}}
}

func (s *services) RunWithServices(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	named, err := s.graph.Services(ctx, ns)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if len(named) == 0 {
		return s.runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
	}
	err = s.refuseUnlessStartable(ctx, ns)
	if err != nil {
		return err
	}
	err = s.runtime.ReserveExecution(ctx, ns, domain.MethodExecute, vars)
	if err != nil {
		return err
	}
	needed, err := s.ServicesOf(ctx, ns)
	if err != nil {
		return err
	}
	defer s.StopUnneeded(context.WithoutCancel(ctx))
	s.hold(needed)
	defer s.letGo(needed)
	for _, service := range needed {
		err = s.startService(ctx, service)
		if err != nil {
			return err
		}
	}
	return s.runtime.BeginExecution(ctx, ns, domain.MethodExecute, vars)
}

func (s *services) refuseUnlessStartable(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := s.runtime.GetRuntime(ctx, ns)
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

func (s *services) ServicesOf(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	visited := map[domain.Namespace]struct{}{ns: {}}
	return s.collectServices(ctx, ns, visited)
}

func (s *services) collectServices(
	ctx context.Context,
	ns domain.Namespace,
	visited map[domain.Namespace]struct{},
) (ordered []domain.Namespace, err error) {
	named, err := s.graph.Services(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("services: %w", err)
	}
	for _, name := range named {
		found, err := s.collectService(ctx, name, visited)
		if err != nil {
			return nil, err
		}
		ordered = append(ordered, found...)
	}
	return ordered, nil
}

func (s *services) collectService(
	ctx context.Context,
	name domain.Namespace,
	visited map[domain.Namespace]struct{},
) ([]domain.Namespace, error) {
	service, err := s.arrow.ResolveCatalogued(ctx, name)
	if err != nil {
		return nil, serviceFailed(name, err)
	}
	if _, seen := visited[service]; seen {
		return nil, nil
	}
	visited[service] = struct{}{}
	own, err := s.collectServices(ctx, service, visited)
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

func (s *services) hold(
	needed []domain.Namespace,
) {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	for _, service := range needed {
		s.held[service]++
	}
}

func (s *services) letGo(
	needed []domain.Namespace,
) {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	for _, service := range needed {
		s.held[service]--
	}
}

func (s *services) startService(
	ctx context.Context,
	service domain.Namespace,
) error {
	err := s.runtime.AwaitStopped(ctx, service)
	if err == nil {
		err = s.beginService(ctx, service)
	}
	if errors.Is(err, errStopping) {
		return s.startService(ctx, service)
	}
	if err != nil {
		return serviceFailed(service, err)
	}
	return nil
}

func (s *services) beginService(
	ctx context.Context,
	service domain.Namespace,
) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	started, err := s.isStarted(ctx, service)
	if err != nil || started {
		return err
	}
	err = s.refuseUnlessStartable(ctx, service)
	if err == nil {
		err = s.runtime.BeginService(ctx, service)
	}
	if !errors.Is(err, apperrors.ErrStateViolation) {
		return err
	}
	return s.unlessChanged(ctx, service, err)
}

func (s *services) unlessChanged(
	ctx context.Context,
	service domain.Namespace,
	refused error,
) error {
	started, err := s.isStarted(ctx, service)
	if err != nil || started {
		return err
	}
	state, err := s.runtime.GetState(ctx, service)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state == domain.ArrowStateStopping || state == domain.ArrowStateDraining {
		return errStopping
	}
	return refused
}

func (s *services) isStarted(
	ctx context.Context,
	service domain.Namespace,
) (bool, error) {
	rt, err := s.runtime.GetRuntime(ctx, service)
	if err != nil {
		return false, fmt.Errorf("get runtime: %w", err)
	}
	if rt == nil {
		return false, nil
	}
	runsItself := rt.Execution == nil || rt.Execution.Method == domain.MethodExecute
	return rt.State == domain.ArrowStateDetached || rt.State == domain.ArrowStateRunning && runsItself, nil
}

func (s *services) StopUnneeded(
	ctx context.Context,
) {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	running, err := s.runtime.ServiceRuns(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "services: running ones not listed, none is stopped", "err", err)
		return
	}
	for _, service := range running {
		s.stopIfUnneeded(ctx, service)
	}
}

func (s *services) stopIfUnneeded(
	ctx context.Context,
	service domain.Namespace,
) {
	if s.held[service] > 0 || s.isNeeded(ctx, service) {
		return
	}
	err := s.runtime.BeginStop(ctx, service)
	if err != nil {
		slog.WarnContext(ctx, "services: one that nothing needs was not stopped", "service", service, "err", err)
	}
}

func (s *services) isNeeded(
	ctx context.Context,
	service domain.Namespace,
) bool {
	dependents, err := s.graph.ServiceDependents(ctx, service)
	if err != nil {
		slog.WarnContext(ctx, "services: dependents unreadable, the service is left running", "service", service, "err", err)
		return true
	}
	return slices.ContainsFunc(dependents, func(dependent domain.Namespace) bool {
		return s.needsServices(ctx, dependent)
	})
}

func (s *services) needsServices(
	ctx context.Context,
	dependent domain.Namespace,
) bool {
	state, err := s.runtime.GetState(ctx, dependent)
	if err != nil {
		slog.WarnContext(ctx, "services: a dependent's state is unreadable, its services are left running", "ns", dependent, "err", err)
		return true
	}
	return state == domain.ArrowStateRunning ||
		state == domain.ArrowStateStopping ||
		state == domain.ArrowStateDraining ||
		state == domain.ArrowStateDetached
}
