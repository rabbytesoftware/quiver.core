package deps

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const rollingRow = domain.Namespace("github.com/char2cs/crowbar@nightly-latest")

type harness struct {
	arrow        Arrow
	deps         *deps
	updatesEnded []domainRuntime.ArrowRuntime
	withdrawn    []domain.Namespace
	withdrawErr  error
}

func (h *harness) withdraw(
	_ context.Context,
	ns domain.Namespace,
) error {
	h.withdrawn = append(h.withdrawn, ns)
	return h.withdrawErr
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := &harness{arrow: a}
	h.deps = New(a, rt, g, bracket.NewTargets(), h.withdraw, func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		h.updatesEnded = append(h.updatesEnded, rt)
	}).(*deps)
	return h
}

func (h *harness) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	if err := h.deps.MarkWanted(ctx, ns); err != nil {
		return false, err
	}
	target, needed, err := h.deps.PlanInstall(ctx, ns, vars)
	if err != nil || !needed {
		return false, err
	}
	job := downloadjob.Job{Namespace: ns, Verb: downloadjob.VerbInstall, Target: target, Variables: vars}
	if err := h.deps.CarryOut(ctx, job); err != nil {
		return false, err
	}
	return true, nil
}

func (h *harness) Uninstall(ctx context.Context, ns domain.Namespace, vars map[string]string) error {
	return h.deps.Uninstall(ctx, ns, vars)
}

func (h *harness) Stop(ctx context.Context, ns domain.Namespace) error {
	return h.deps.Stop(ctx, ns)
}

func (h *harness) onRuntimeEnded(ctx context.Context, rt domainRuntime.ArrowRuntime) {
	h.deps.OnRuntimeEnded(ctx, rt)
}

func (h *harness) onUninstallEnded(ctx context.Context, rt domainRuntime.ArrowRuntime) {
	h.deps.onUninstallEnded(ctx, rt)
}

func (h *harness) installOneDep(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return h.deps.installOneDep(ctx, downloadjob.Job{}, ns)
}

func (h *harness) syncDeps(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return h.deps.syncDeps(ctx, downloadjob.Job{Namespace: ns})
}

func (h *harness) maybeAutoUninstallStopped(ctx context.Context, ns domain.Namespace) {
	h.deps.maybeAutoUninstallStopped(ctx, ns)
}

const (
	shop     = domain.Namespace("github.com/acme/shop@stable")
	blog     = domain.Namespace("github.com/acme/blog@stable")
	database = domain.Namespace("github.com/acme/database@v2")
	disk     = domain.Namespace("github.com/acme/disk@v1")
	cache    = domain.Namespace("github.com/acme/cache@v7")
)

var errRefused = errors.New("refused")

type servicesWorld struct {
	*deps
	arrow   *mocks.MockArrow
	runtime *mocks.MockRuntime
	graph   *mocks.MockGraph
	mu      sync.Mutex
	named   map[domain.Namespace][]domain.Namespace
	rows    map[domain.Namespace]domainRuntime.ArrowRuntime
	leaving map[domain.Namespace]chan struct{}
	log     []string
}

func newServicesWorld(
	named map[domain.Namespace][]domain.Namespace,
) *servicesWorld {
	w := &servicesWorld{
		named:   named,
		rows:    make(map[domain.Namespace]domainRuntime.ArrowRuntime),
		leaving: make(map[domain.Namespace]chan struct{}),
	}
	for _, ns := range []domain.Namespace{shop, blog, database, disk, cache} {
		w.set(ns, domain.ArrowStateReady, nil)
	}
	w.arrow = &mocks.MockArrow{ResolveCataloguedFn: w.resolve}
	w.runtime = &mocks.MockRuntime{
		GetStateFn:       w.state,
		GetRuntimeFn:     w.row,
		AwaitStoppedFn:   w.awaitStopped,
		BeginExecutionFn: w.beginExecution,
		BeginServiceFn:   w.beginService,
		BeginStopFn:      w.beginStop,
		ServiceRunsFn:    w.serviceRuns,
	}
	w.graph = &mocks.MockGraph{ServicesFn: w.servicesNamed, ServiceDependentsFn: w.dependents}
	w.deps = New(w.arrow, w.runtime, w.graph, nil, func(context.Context, domain.Namespace) error { return nil }, func(context.Context, domainRuntime.ArrowRuntime) {}).(*deps)
	return w
}

func (w *servicesWorld) set(
	ns domain.Namespace,
	state domain.ArrowState,
	run *domainRuntime.Execution,
) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.rows[ns] = domainRuntime.ArrowRuntime{Ref: ns, State: state, Execution: run}
}

func (w *servicesWorld) resolve(
	_ context.Context,
	name domain.Namespace,
) (domain.Namespace, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for ns := range w.rows {
		if ns == name || ns.BareNamespace() == name {
			return ns, nil
		}
	}
	return "", apperrors.ErrNotFound
}

func (w *servicesWorld) state(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rows[ns].State, nil
}

func (w *servicesWorld) row(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	row, known := w.rows[ns]
	if !known {
		return nil, nil
	}
	return &row, nil
}

func (w *servicesWorld) awaitStopped(
	ctx context.Context,
	ns domain.Namespace,
) error {
	select {
	case <-w.leftStopping(ns):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *servicesWorld) leftStopping(
	ns domain.Namespace,
) <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.leaving[ns] == nil {
		w.leaving[ns] = make(chan struct{})
	}
	left := w.leaving[ns]
	state := w.rows[ns].State
	if state != domain.ArrowStateStopping && state != domain.ArrowStateDraining {
		w.tell(ns)
	}
	return left
}

func (w *servicesWorld) tell(
	ns domain.Namespace,
) {
	if w.leaving[ns] == nil {
		return
	}
	close(w.leaving[ns])
	w.leaving[ns] = nil
}

func (w *servicesWorld) forget(
	ns domain.Namespace,
) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.rows, ns)
	w.tell(ns)
}

func (w *servicesWorld) beginService(
	_ context.Context,
	ns domain.Namespace,
) error {
	return w.begin(ns, "service", &domainRuntime.Execution{Method: domain.MethodExecute, Service: true})
}

func (w *servicesWorld) beginExecution(
	_ context.Context,
	ns domain.Namespace,
	method string,
	_ map[string]string,
) error {
	return w.begin(ns, "start", &domainRuntime.Execution{Method: method})
}

func (w *servicesWorld) begin(
	ns domain.Namespace,
	as string,
	run *domainRuntime.Execution,
) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.rows[ns].State != domain.ArrowStateReady && w.rows[ns].State != domain.ArrowStateOutdated {
		return apperrors.NewStateViolation("run", string(w.rows[ns].State))
	}
	w.log = append(w.log, as+" "+nameOf(ns))
	w.rows[ns] = domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateRunning, Execution: run}
	return nil
}

func (w *servicesWorld) beginStop(
	_ context.Context,
	ns domain.Namespace,
) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.log = append(w.log, "stop "+nameOf(ns))
	w.rows[ns] = domainRuntime.ArrowRuntime{
		Ref: ns, State: domain.ArrowStateStopping, Execution: &domainRuntime.Execution{Method: domain.MethodStop},
	}
	return nil
}

func (w *servicesWorld) end(
	ns domain.Namespace,
	last domainRuntime.Return,
) {
	w.OnRuntimeEnded(context.Background(), w.settle(ns, last))
}

func (w *servicesWorld) settle(
	ns domain.Namespace,
	last domainRuntime.Return,
) domainRuntime.ArrowRuntime {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.rows[ns] = domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateReady, LastReturn: &last}
	w.tell(ns)
	return w.rows[ns]
}

func (w *servicesWorld) serviceRuns(
	context.Context,
) (running []domain.Namespace, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for ns, row := range w.rows {
		if row.State == domain.ArrowStateRunning && row.Execution != nil && row.Execution.Service {
			running = append(running, ns)
		}
	}
	slices.Sort(running)
	return running, nil
}

func (w *servicesWorld) servicesNamed(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return w.named[ns], nil
}

func (w *servicesWorld) dependents(
	_ context.Context,
	service domain.Namespace,
) (dependents []domain.Namespace, err error) {
	for ns, named := range w.named {
		if slices.Contains(named, service) || slices.Contains(named, service.BareNamespace()) {
			dependents = append(dependents, ns)
		}
	}
	return dependents, nil
}

func (w *servicesWorld) happened() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.log)
}

func (w *servicesWorld) states(
	of ...domain.Namespace,
) []domain.ArrowState {
	w.mu.Lock()
	defer w.mu.Unlock()
	states := make([]domain.ArrowState, len(of))
	for i, ns := range of {
		states[i] = w.rows[ns].State
	}
	return states
}

func (w *servicesWorld) run(
	t *testing.T,
	ns domain.Namespace,
) error {
	t.Helper()
	return w.RunWithServices(t.Context(), ns, nil)
}

func nameOf(
	ns domain.Namespace,
) string {
	return ns.BareNamespace().String()[len("github.com/acme/"):]
}
