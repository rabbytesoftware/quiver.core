package removal

import (
	"context"
	"slices"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	app    = domain.Namespace("github.com/acme/app@stable")
	server = domain.Namespace("github.com/acme/server@stable")
	maps   = domain.Namespace("github.com/acme/maps@stable")
	skins  = domain.Namespace("github.com/acme/skins@stable")
	idle   = domain.Namespace("github.com/acme/idle@stable")
)

type family struct {
	mu        sync.Mutex
	states    map[domain.Namespace]domain.ArrowState
	linked    []domain.Namespace
	stops     map[domain.Namespace]domainRuntime.Return
	needing   map[domain.Namespace][]domain.Namespace
	reasons   map[domain.Namespace]string
	errors    map[string]error
	calls     []string
	awaited   chan domain.Namespace
	finishes  map[domain.Namespace]chan struct{}
	refuseAt  map[int]error
	ending    map[domain.Namespace]domain.ArrowState
	asked     int
	waiting   map[domain.Namespace]func()
	withdrawn []domain.Namespace
	asking    func(ns domain.Namespace)
}

func newFamily() *family {
	return &family{
		states: map[domain.Namespace]domain.ArrowState{
			server: domain.ArrowStateReady,
			maps:   domain.ArrowStateReady,
			skins:  domain.ArrowStateOutdated,
			idle:   domain.ArrowStateAbsent,
		},
		linked:   []domain.Namespace{idle, maps, skins},
		errors:   map[string]error{},
		reasons:  map[domain.Namespace]string{},
		awaited:  make(chan domain.Namespace, 4),
		finishes: map[domain.Namespace]chan struct{}{},
	}
}

func (f *family) removal() *Removal {
	return f.removalInTurn(parentturn.New(f, f))
}

func (f *family) removalInTurn(
	turns Turns,
) *Removal {
	return New(f, f, f, f, f, turns, f.withdraw, f.mayWait)
}

func (f *family) ParentOf(
	_ context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	if slices.Contains(f.linked, extension) {
		return server, true, nil
	}
	return "", false, nil
}

func (f *family) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if ns.BareNamespace() == server.BareNamespace() {
		return &domain.Arrow{}, nil
	}
	return &domain.Arrow{Extends: &domain.Extends{Arrow: server.BareNamespace()}}, nil
}

func (f *family) remove(
	ctx context.Context,
	removal *Removal,
) error {
	return removal.RemoveWithParent(ctx, server, f.mayGo, f.leave)
}

func (f *family) mayWait(
	_ context.Context,
	ns domain.Namespace,
) error {
	if f.asking != nil {
		f.asking(ns)
	}
	return f.errors["may wait "+ns.String()]
}

func (f *family) mayGo(
	context.Context,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	if err, refuses := f.refuseAt[f.asked]; refuses {
		return err
	}
	return f.errors["may go"]
}

func (f *family) record(
	call string,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	return f.errors[call]
}

func (f *family) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *family) be(
	ns domain.Namespace,
	state domain.ArrowState,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[ns] = state
}

func (f *family) ExtensionsOf(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return f.linked, f.errors["extensions"]
}

func (f *family) BeginStop(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := f.record("stop " + ns.String()); err != nil {
		return err
	}
	f.be(ns, domain.ArrowStateStopping)
	return nil
}

func (f *family) AwaitStopped(
	_ context.Context,
	ns domain.Namespace,
) error {
	f.be(ns, domain.ArrowStateReady)
	return f.errors["await stop"]
}

func (f *family) Dependents(
	_ context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return f.needing[ns], f.errors["dependents"]
}

func (f *family) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.states[ns], f.errors["state"]
}

func (f *family) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if stop, stopped := f.stops[ns]; stopped && f.states[ns] == domain.ArrowStateReady {
		return &domainRuntime.ArrowRuntime{Ref: ns, State: f.states[ns], LastReturn: &stop}, f.errors["runtime"]
	}
	reason := f.reasons[ns]
	last := &domainRuntime.Return{Steps: []domainRuntime.StepProgress{{Error: &reason}}}
	return &domainRuntime.ArrowRuntime{Ref: ns, State: f.states[ns], LastReturn: last}, f.errors["runtime"]
}

func (f *family) BeginUninstall(
	ctx context.Context,
	ns domain.Namespace,
	_ map[string]string,
) error {
	if err := f.record("uninstall " + ns.String()); err != nil {
		return err
	}
	state, err := f.GetState(ctx, ns)
	if err != nil || !state.CanBegin(domain.MethodUninstall) {
		return apperrors.NewStateViolation("uninstall", string(state))
	}
	f.be(ns, domain.ArrowStateUninstalling)
	return nil
}

func (f *family) AwaitUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if finish, held := f.finishes[ns]; held {
		f.awaited <- ns
		select {
		case <-finish:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.be(ns, domain.ArrowStateAbsent)
	if _, fails := f.reasons[ns]; fails {
		f.be(ns, domain.ArrowStateReady)
	}
	return f.errors["await"]
}

func (f *family) withdraw(
	_ context.Context,
	ns domain.Namespace,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.withdrawn = append(f.withdrawn, ns)
	if stop, waits := f.waiting[ns]; waits {
		stop()
		delete(f.waiting, ns)
	}
	if ended, ends := f.ending[ns]; ends {
		f.states[ns] = ended
		delete(f.ending, ns)
	}
	return f.errors["withdraw "+ns.String()]
}

func (f *family) leave(
	context.Context,
) error {
	return f.record("leave")
}
