package extension

import (
	"context"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	server = domain.Namespace("github.com/acme/server@stable")
	maps   = domain.Namespace("github.com/acme/maps@stable")
	skins  = domain.Namespace("github.com/acme/skins@stable")
	idle   = domain.Namespace("github.com/acme/idle@stable")
)

type family struct {
	mu       sync.Mutex
	states   map[domain.Namespace]domain.ArrowState
	linked   []domain.Namespace
	reasons  map[domain.Namespace]string
	errors   map[string]error
	calls    []string
	awaited  chan domain.Namespace
	finishes map[domain.Namespace]chan struct{}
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
		reasons:  map[domain.Namespace]string{},
		errors:   map[string]error{},
		awaited:  make(chan domain.Namespace, 4),
		finishes: map[domain.Namespace]chan struct{}{},
	}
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
	return f.errors["withdraw "+ns.String()]
}

func (f *family) mayGo(
	context.Context,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.errors["may go"]
}

func (f *family) leave(
	context.Context,
) error {
	return f.record("leave")
}

func (f *family) remove(
	ctx context.Context,
	extensions Extension,
) error {
	return extensions.RemoveWithParent(ctx, server, f.mayGo, f.leave)
}
