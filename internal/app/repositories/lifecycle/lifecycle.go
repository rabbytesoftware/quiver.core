package lifecycle

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Lifecycle interface {
	Install(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (bool, error)
	Uninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	Execute(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	Update(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (bool, error)
	Stop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Reset(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Recheck(
		ctx context.Context,
		ns domain.Namespace,
	) (models.UpdateResult, error)
	Settling(ns domain.Namespace) bool
	HoldBadge(ns domain.Namespace) bool
	UpdateTarget(ns domain.Namespace) (domain.Available, bool)
	Drain(ctx context.Context) error
	Methods(
		ctx context.Context,
		arrow domain.Arrow,
	) ([]domain.MethodEntry, error)
	StopUnneededServices(
		ctx context.Context,
	)
	Start() error
}

// Arrow is what the lifecycle needs from the arrow catalog.
type Arrow interface {
	bracket.Arrow
	settle.Arrow
	deps.Arrow
}

// Runtime is what the lifecycle needs from the runtime repository.
type Runtime interface {
	bracket.Runtime
	settle.Runtime
	deps.Runtime
	OnRuntimeEnded(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
}

// Graph is what the lifecycle needs from the dependency graph.
type Graph interface {
	bracket.Graph
	deps.Graph
}

type lifecycle struct {
	runtime  Runtime
	targets  bracket.Targets
	commits  commits.Commits
	settler  settle.Settler
	deps     deps.Deps
	updater  bracket.Updater
	advancer bracket.Advancer
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
) Lifecycle {
	targets := bracket.NewTargets()
	inFlight := commits.New()
	settler := settle.New(arrow, runtime, targets, inFlight)
	depsRunner := deps.New(arrow, runtime, graph, targets, settler.OnUpdateEnded)

	return &lifecycle{
		runtime:  runtime,
		targets:  targets,
		commits:  inFlight,
		settler:  settler,
		deps:     depsRunner,
		updater:  bracket.NewUpdater(arrow, runtime, targets, settler, depsRunner, depsRunner),
		advancer: bracket.NewAdvancer(arrow, runtime, graph, targets),
	}
}

func (l *lifecycle) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	return l.deps.Install(ctx, ns, vars)
}

func (l *lifecycle) Uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	return l.deps.Uninstall(ctx, ns, vars)
}

func (l *lifecycle) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	return l.updater.Execute(ctx, ns, method, vars)
}

func (l *lifecycle) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	return l.updater.Update(ctx, ns, vars)
}

func (l *lifecycle) Stop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return l.deps.Stop(ctx, ns)
}

func (l *lifecycle) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return l.updater.Reset(ctx, ns)
}

func (l *lifecycle) Recheck(
	ctx context.Context,
	ns domain.Namespace,
) (models.UpdateResult, error) {
	return l.advancer.Recheck(ctx, ns)
}

func (l *lifecycle) Settling(ns domain.Namespace) bool {
	return l.settler.Settling(ns)
}

func (l *lifecycle) HoldBadge(ns domain.Namespace) bool {
	return l.settler.HoldBadge(ns)
}

func (l *lifecycle) UpdateTarget(ns domain.Namespace) (domain.Available, bool) {
	return l.targets.Peek(ns)
}

func (l *lifecycle) Drain(ctx context.Context) error {
	return l.commits.Drain(ctx)
}

func (l *lifecycle) Methods(
	ctx context.Context,
	arrow domain.Arrow,
) ([]domain.MethodEntry, error) {
	return l.deps.Methods(ctx, arrow)
}

func (l *lifecycle) StopUnneededServices(
	ctx context.Context,
) {
	l.deps.StopUnneeded(ctx)
}

func (l *lifecycle) Start() error {
	if err := l.runtime.OnRuntimeEnded(l.deps.OnRuntimeEnded); err != nil {
		return fmt.Errorf("lifecycle: subscribe runtime ended: %w", err)
	}
	return nil
}
