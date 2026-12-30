package switching_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/switching"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
)

var (
	errBroken  = errors.New("broken")
	installed  = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	oldRelease = domain.Resolved{Ref: "v1.0.0", Commit: "c1", Fingerprint: "c1"}
	newRelease = domain.Available{Ref: "nightly", Commit: "c2"}
)

type arrows struct {
	mocks.MockArrow
	*world
}

type runtimes struct {
	mocks.MockRuntime
	*world
}

type dependents struct {
	mocks.MockGraph
	*world
}

type updates struct {
	bracket.Updater
	*world
}

type world struct {
	rows     map[domain.Namespace]domain.Arrow
	runtimes map[domain.Namespace]domainRuntime.ArrowRuntime
	files    map[domain.Namespace]string
	offered  domain.Arrow
	fails    map[string]error
	needing  []domain.Namespace
	onSave   func()
	placed   map[domain.Namespace]domain.Namespace
	calls    []string
	asked    map[string]string
	settle   func()
	commits  commits.Commits
	targets  bracket.Targets
	switcher switching.Switcher
}

func newWorld(
	state domain.ArrowState,
) *world {
	w := &world{
		rows:     map[domain.Namespace]domain.Arrow{stable: installedRow()},
		runtimes: map[domain.Namespace]domainRuntime.ArrowRuntime{stable: ranOnce(stable, state)},
		files:    map[domain.Namespace]string{stable: "mine"},
		offered: domain.Arrow{
			Namespace: nightly, SelectorKind: domain.SelectorPointerChannel,
			Resolved: domain.Resolved{Ref: newRelease.Ref, Commit: newRelease.Commit},
			Targets:  map[domain.OS]domain.Target{domain.CurrentOS(): {}},
		},
		fails:   map[string]error{},
		placed:  map[domain.Namespace]domain.Namespace{},
		commits: commits.New(),
		targets: bracket.NewTargets(),
		settle:  func() {},
	}
	w.restart()
	return w
}

func installedRow() domain.Arrow {
	return domain.Arrow{
		Namespace: stable, SelectorKind: domain.SelectorOrderedChannel, Resolved: oldRelease,
		InstalledAt: installed, UserInstalled: true, Available: &domain.Available{Ref: "v1.1.0", Commit: "c9"},
		Netbridge: []netbridge.PortDef{{Name: "api"}},
	}
}

func ranOnce(
	ns domain.Namespace,
	state domain.ArrowState,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{Ref: ns, State: state, LastReturn: &domainRuntime.Return{
		Method: domain.MethodExecute, Variables: map[string]string{"GREETING": "ahoy", "api": "9310"},
	}}
}

func (w *world) restart() {
	w.switcher = switching.New(&arrows{world: w}, &runtimes{world: w}, &dependents{world: w},
		w.targets, w.commits, &updates{world: w})
}

func (w *world) did(
	call string,
) error {
	w.calls = append(w.calls, call)
	return w.fails[call]
}

func (w *world) ask(
	ctx context.Context,
	selector string,
	vars map[string]string,
) (domain.Namespace, bool, error) {
	return w.switcher.Switch(ctx, stable, selector, vars)
}

func (w *world) snapshot() (map[domain.Namespace]domain.Arrow, map[domain.Namespace]string) {
	return maps.Clone(w.rows), maps.Clone(w.files)
}

func (w *world) begins(
	t *testing.T,
) {
	t.Helper()
	row, updating, err := w.ask(t.Context(), "nightly", map[string]string{"PLACE": "sea"})
	require.NoError(t, err)
	require.True(t, updating)
	require.Equal(t, nightly, row)
}

func (w *arrows) ResolveCatalogued(
	_ context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	if _, ok := w.rows[ns]; !ok {
		return "", apperrors.ErrNotFound
	}
	return ns, nil
}

func (w *arrows) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if err := w.fails["get "+ns.Ref()]; err != nil {
		return nil, err
	}
	row, ok := w.rows[ns]
	if !ok {
		return nil, apperrors.ErrNotFound
	}
	return &row, nil
}

func (w *arrows) ResolveRelease(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return &w.offered, w.fails["resolve"]
}

func (w *arrows) Add(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := w.did("add " + ns.Ref()); err != nil {
		return err
	}
	if _, ok := w.rows[ns]; !ok {
		w.rows[ns] = w.offered
	}
	return nil
}

func (w *arrows) Save(
	ctx context.Context,
	row domain.Arrow,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := w.did("save " + row.Namespace.Ref()); err != nil {
		return err
	}
	if w.onSave != nil {
		w.onSave()
	}
	w.rows[row.Namespace] = row
	return nil
}

func (w *arrows) Remove(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := w.did("remove " + ns.Ref()); err != nil {
		return err
	}
	delete(w.rows, ns)
	delete(w.files, ns)
	return nil
}

func (w *arrows) MoveWorkDir(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := w.did("move to " + to.Ref()); err != nil {
		return err
	}
	if w.files[from] != "" && w.files[to] != "" {
		return apperrors.ErrAlreadyExists
	}
	if w.files[from] != "" {
		w.files[to] = w.files[from]
		delete(w.files, from)
	}
	return nil
}

func (w *runtimes) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return w.runtimes[ns].State, w.fails["state "+ns.Ref()]
}

func (w *runtimes) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	err := w.fails["state "+ns.Ref()]
	if _, isMoved := w.files[nightly]; isMoved {
		err = errors.Join(err, w.fails["runtime "+ns.Ref()])
	}
	if err != nil {
		return nil, err
	}
	rt, ok := w.runtimes[ns]
	if !ok {
		return nil, nil
	}
	return &rt, nil
}

func (w *runtimes) TakeOver(
	_ context.Context,
	_ domain.Namespace,
	row *domain.Arrow,
	lastRun *domainRuntime.Return,
) error {
	if err := w.did("take over " + row.Namespace.Ref()); err != nil {
		return err
	}
	w.runtimes[row.Namespace] = domainRuntime.ArrowRuntime{Ref: row.Namespace, State: domain.ArrowStateReady, LastReturn: lastRun}
	return nil
}

func (w *runtimes) Forget(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := w.did("forget " + ns.Ref()); err != nil {
		return err
	}
	delete(w.runtimes, ns)
	return nil
}

func (w *dependents) DependentsNaming(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return append(w.placedIn(stable), w.needing...), w.fails["dependents"]
}

func (w *world) placedIn(
	parent domain.Namespace,
) []domain.Namespace {
	var extensions []domain.Namespace
	for extension, in := range w.placed {
		if in == parent {
			extensions = append(extensions, extension)
		}
	}
	return extensions
}

func (w *dependents) ExtensionsOf(
	_ context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	return w.placedIn(parent), w.fails["extensions"]
}

func (w *dependents) ParentOf(
	_ context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, isPlaced bool, err error) {
	parent, isPlaced = w.placed[extension]
	return parent, isPlaced, w.fails["parent"]
}

func (w *dependents) PlaceExtension(
	_ context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	if err := w.did("place " + extension.Ref() + " in " + parent.Ref()); err != nil {
		return err
	}
	w.placed[extension] = parent
	return nil
}

func (w *updates) UpdateTo(
	_ context.Context,
	ns domain.Namespace,
	target domain.Available,
	vars map[string]string,
) error {
	w.asked = vars
	if err := w.did("update " + ns.Ref() + " to " + target.Ref); err != nil {
		return err
	}
	w.runtimes[ns] = domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateUpdating}
	return nil
}

func (w *updates) AwaitSettled(
	_ context.Context,
	ns domain.Namespace,
) (isSettled bool) {
	w.settle()
	return !w.targets.Pending(ns) && !w.commits.InFlight(ns)
}
