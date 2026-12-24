package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type harness struct {
	targets bracket.Targets
	commits *mocks.WatchedCommits
	settler *settler
	deps    deps.Deps
	updater bracket.Updater
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := &harness{
		targets: bracket.NewTargets(),
		commits: mocks.NewWatchedCommits(),
	}
	h.settler = New(a, rt, h.targets, h.commits, deps.NewTargetDeps(a, rt, g)).(*settler)
	h.deps = deps.New(a, rt, g, h.targets, h.settler.OnUpdateEnded)
	h.updater = bracket.NewUpdater(a, rt, h.targets, h.settler, h.deps, h.deps)
	return h
}

func (h *harness) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	return h.updater.Execute(ctx, ns, method, vars)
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
	isAdmitted := !h.commits.IsDraining()
	settled := h.commits.NextDone()
	h.deps.OnRuntimeEnded(ctx, rt)
	if !isAdmitted {
		return
	}
	<-settled
}

func (h *harness) onUpdateEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	isAdmitted := !h.commits.IsDraining()
	settled := h.commits.NextDone()
	h.settler.OnUpdateEnded(ctx, rt)
	if !isAdmitted {
		return
	}
	<-settled
}
