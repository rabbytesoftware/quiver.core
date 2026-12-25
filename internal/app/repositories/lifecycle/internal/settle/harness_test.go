package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type beginning struct {
	*mocks.MockRuntime
	begun chan struct{}
}

func (b *beginning) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	err := b.MockRuntime.BeginUpdate(ctx, order)
	if err == nil {
		b.begun <- struct{}{}
	}
	return err
}

type harness struct {
	targets bracket.Targets
	commits *mocks.Commits
	kept    *mocks.Manifests
	settler *settler
	deps    deps.Deps
	updater bracket.Updater
	runtime *beginning
	waits   bool
}

func newDetachedUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := &harness{
		targets: bracket.NewTargets(),
		commits: mocks.NewCommits(),
		kept:    &mocks.Manifests{},
		runtime: &beginning{MockRuntime: rt, begun: make(chan struct{}, 1)},
	}
	entered := entrance.New(hold.New(), g)
	h.settler = New(a, rt, h.targets, h.commits, deps.NewTargetDeps(a, rt, g, withdrawNothing), h.kept).(*settler)
	h.deps = deps.New(a, rt, g, h.targets, entered, service.New(a, rt, g), withdrawNothing, h.onUpdateEnded)
	h.updater = bracket.NewUpdater(a, h.runtime, g, h.targets, h.settler, h.deps, h.deps, h.kept, &mocks.Failures{}, entered)
	return h
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := newDetachedUC(a, rt, g)
	h.waits = true
	return h
}

func (h *harness) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if method != domain.MethodUpdate {
		return h.updater.Execute(ctx, ns, method, vars)
	}
	_, err := h.Update(ctx, ns, vars)
	return err
}

func withdrawNothing(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

func updateJob(
	ns domain.Namespace,
	target domain.Available,
	vars map[string]string,
) downloadjob.Job {
	return downloadjob.Job{ID: "job-1", Namespace: ns, Verb: downloadjob.VerbUpdate, Target: target, Variables: vars, Holding: "/held"}
}

func (h *harness) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	target, ahead, err := h.updater.PlanUpdate(ctx, ns, vars)
	if err != nil || !ahead {
		return false, err
	}
	ended := make(chan error, 1)
	go func() { ended <- h.updater.CarryOut(ctx, updateJob(ns, target, vars)) }()
	select {
	case <-h.runtime.begun:
		return true, nil
	case err := <-ended:
		return false, err
	}
}

func (h *harness) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return h.updater.Reset(ctx, ns)
}

func (h *harness) Settling(
	ns domain.Namespace,
) bool {
	return h.settler.Settling(ns)
}

func (h *harness) HoldBadge(
	ns domain.Namespace,
) bool {
	return h.settler.HoldBadge(ns)
}

func (h *harness) Drain(
	ctx context.Context,
) error {
	return h.commits.Drain(ctx)
}

func (h *harness) onRuntimeEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	h.deps.OnRuntimeEnded(ctx, rt)
}

func (h *harness) onUpdateEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	h.settler.OnUpdateEnded(ctx, rt)
	if h.waits {
		h.commits.Wait()
	}
}
