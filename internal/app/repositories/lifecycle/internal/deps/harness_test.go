package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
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

func noJob(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return false, nil
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := &harness{arrow: a}
	extensions := extension.New(a, rt, g, h.withdraw, noJob, domain.CurrentOS())
	h.deps = New(a, rt, g, bracket.NewTargets(), service.New(a, rt, g), extensions, h.withdraw, func(_ context.Context, rt domainRuntime.ArrowRuntime) {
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

func (h *harness) Uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	return h.deps.Uninstall(ctx, ns, vars)
}

func (h *harness) Stop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return h.deps.Stop(ctx, ns)
}

func (h *harness) onRuntimeEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	h.deps.OnRuntimeEnded(ctx, rt)
}

func (h *harness) onUninstallEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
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

func (h *harness) maybeAutoUninstallStopped(
	ctx context.Context,
	ns domain.Namespace,
) {
	h.deps.maybeAutoUninstallStopped(ctx, ns)
}
