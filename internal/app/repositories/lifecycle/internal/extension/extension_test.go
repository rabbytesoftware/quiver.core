package extension

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	app         = domain.Namespace("github.com/acme/app@stable")
	server      = domain.Namespace("github.com/acme/server@stable")
	maps        = domain.Namespace("github.com/acme/maps@stable")
	skins       = domain.Namespace("github.com/acme/skins@stable")
	olderServer = domain.Namespace("github.com/acme/server@v1.*")
	idle        = domain.Namespace("github.com/acme/idle@stable")
)

type family struct {
	mu       sync.Mutex
	states   map[domain.Namespace]domain.ArrowState
	rows     map[domain.Namespace]domain.Arrow
	releases []domain.Arrow
	linked   []domain.Namespace
	parents  map[domain.Namespace]domain.Namespace
	jobs     map[domain.Namespace]bool
	stops    map[domain.Namespace]domainRuntime.Return
	needing  map[domain.Namespace][]domain.Namespace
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
		rows:     map[domain.Namespace]domain.Arrow{},
		linked:   []domain.Namespace{idle, maps, skins},
		reasons:  map[domain.Namespace]string{},
		errors:   map[string]error{},
		awaited:  make(chan domain.Namespace, 4),
		finishes: map[domain.Namespace]chan struct{}{},
	}
}

func (f *family) extensions() Extension {
	return New(f, f, f, f.withdraw, f.hasJob, domain.OSLinuxAMD64)
}

func (f *family) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	row, found := f.rows[ns]
	if !found {
		return nil, apperrors.ErrNotFound
	}
	return &row, nil
}

func (f *family) ParentVersions(
	_ context.Context,
	parent domain.Namespace,
) (versions []domain.Arrow, err error) {
	for _, ns := range []domain.Namespace{server, olderServer} {
		if ns.BareNamespace() != parent {
			continue
		}
		version := f.rows[ns]
		version.Namespace = ns
		versions = append(versions, version)
	}
	return versions, f.errors["versions"]
}

func (f *family) AdvanceToAccepted(
	_ context.Context,
	ns domain.Namespace,
	accepts func(extension domain.Arrow) bool,
) (bool, error) {
	if err := f.record("walk the releases of " + ns.String()); err != nil {
		return false, err
	}
	for _, release := range f.releases {
		if !accepts(release) {
			continue
		}
		f.rows[ns] = release
		return true, nil
	}
	return false, nil
}

func (f *family) MarkUserInstalled(
	_ context.Context,
	ns domain.Namespace,
) error {
	return f.record("want " + ns.String())
}

func (f *family) LinkExtension(
	_ context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	return f.record("link " + extension.String() + " to " + parent.String())
}

func (f *family) UnlinkExtension(
	_ context.Context,
	extension domain.Namespace,
) error {
	return f.record("unlink " + extension.String())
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

func (f *family) ParentOf(
	_ context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	parent, linked = f.parents[extension]
	return parent, linked, f.errors["parent"]
}

func (f *family) hasJob(
	_ context.Context,
	ns domain.Namespace,
) (bool, error) {
	return f.jobs[ns], f.errors["job"]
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

func (f *family) GetDependents(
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

func TestExtension_JoinsAParentAndLeavesWithIt(
	t *testing.T,
) {
	family := newAdmissionFamily()
	extensions := family.extensions()

	require.NoError(t, extensions.JoinParent(t.Context(), maps))
	require.NoError(t, family.remove(t.Context(), extensions))

	assert.Equal(t, []string{linkMaps, uninstallMaps, uninstallSkins, "leave"}, family.recorded())
}
