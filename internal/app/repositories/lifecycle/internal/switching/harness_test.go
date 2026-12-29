package switching_test

import (
	"context"
	"errors"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/switching"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
)

var errBroken = errors.New("broken")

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

type world struct {
	deps.Deps

	rows    map[domain.Namespace]*domain.Arrow
	states  map[domain.Namespace]domain.ArrowState
	files   map[domain.Namespace]bool
	fails   map[string]error
	needing []domain.Namespace
	offered *domain.Arrow
	ended   chan domainRuntime.ArrowRuntime
	calls   []string

	unreadable string
	answers    map[string]string
	commits    commits.Commits
	targets    bracket.Targets
}

func newWorld(
	state domain.ArrowState,
) *world {
	return &world{
		rows:    map[domain.Namespace]*domain.Arrow{stable: runnable(stable)},
		states:  map[domain.Namespace]domain.ArrowState{stable: state},
		files:   map[domain.Namespace]bool{stable: true},
		fails:   map[string]error{},
		offered: runnable(nightly),
		ended:   make(chan domainRuntime.ArrowRuntime, 1),
		commits: commits.New(),
		targets: bracket.NewTargets(),
	}
}

func runnable(
	ns domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{
		Namespace: ns,
		Variables: []domain.Variable{{Name: "GREETING", Default: "hello"}, {Name: "PLACE", Default: "here"}, {Name: "KEY"}},
		Targets: map[domain.OS]domain.Target{domain.CurrentOS(): {
			Lifecycle: domain.TargetLifecycle{Install: domainStep.StepList{domainStep.RunStep{}}},
		}},
	}
}

func (w *world) did(
	call string,
) error {
	w.calls = append(w.calls, call)
	return w.fails[call]
}

func (w *arrows) ResolveCatalogued(
	_ context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	if err := w.fails["resolve "+ns.Ref()]; err != nil {
		return "", err
	}
	if w.rows[ns] == nil {
		return "", apperrors.ErrNotFound
	}
	return ns, nil
}

func (w *arrows) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return w.rows[ns], w.fails["get "+ns.Ref()]
}

func (w *arrows) Add(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := w.did("add " + ns.Ref()); err != nil {
		return err
	}
	if w.rows[ns] == nil {
		w.rows[ns] = w.offered
	}
	w.fails[w.unreadable] = errBroken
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

func (w *arrows) AdmitWorkDirMove(
	context.Context,
	domain.Namespace,
	domain.Namespace,
) error {
	return w.fails["folders"]
}

func (w *arrows) MoveWorkDir(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := w.did("move " + from.Ref() + " " + to.Ref()); err != nil {
		return err
	}
	w.files[to] = w.files[to] || w.files[from]
	delete(w.files, from)
	return nil
}

func (w *runtimes) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return w.states[ns], w.fails["state "+ns.Ref()]
}

func (w *runtimes) ListenEnded(
	context.Context,
	domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	return w.ended, func() {}, w.fails["listen"]
}

func (w *runtimes) Forget(
	_ context.Context,
	ns domain.Namespace,
) error {
	return w.did("forget " + ns.Ref())
}

func (w *dependents) GetDependents(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return w.needing, w.fails["dependents"]
}

func (w *world) Install(
	_ context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	w.answers = vars
	if err := w.did("install " + ns.Ref()); err != nil {
		return false, err
	}
	return w.targets.Pending(ns), nil
}

func (w *world) Uninstall(
	_ context.Context,
	ns domain.Namespace,
	_ map[string]string,
) error {
	return w.did("uninstall " + ns.Ref())
}

func (w *world) endsUninstall(
	outcome domainRuntime.ExecutionOutcome,
) {
	state := domain.ArrowStateReady
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		state = domain.ArrowStateAbsent
	}
	w.ended <- domainRuntime.ArrowRuntime{Ref: stable, State: state, LastReturn: &domainRuntime.Return{
		Method:    domain.MethodUninstall,
		Outcome:   outcome,
		Variables: map[string]string{"GREETING": "ahoy", "PLACE": "here", "KEY": "secret", "REF": "v1", "api": "9310"},
	}}
}

func (w *world) switcher(
	arrow switching.Arrow,
	verbs deps.Deps,
) switching.Switcher {
	return switching.New(arrow, &runtimes{world: w}, &dependents{world: w}, w.targets, w.commits, verbs)
}

func (w *world) ask(
	ctx context.Context,
	selector string,
	vars map[string]string,
) (domain.Namespace, bool, error) {
	return w.switcher(&arrows{world: w}, w).Switch(ctx, stable, selector, vars)
}
