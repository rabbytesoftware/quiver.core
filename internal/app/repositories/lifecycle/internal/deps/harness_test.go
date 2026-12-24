package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

func withdrawNothing(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := &harness{arrow: a}
	h.deps = New(a, rt, g, bracket.NewTargets(), entrance.New(hold.New(), g), service.New(a, rt, g), h.withdraw, func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		h.updatesEnded = append(h.updatesEnded, rt)
	}).(*deps)
	return h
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

type library struct {
	arrow   *mocks.MockArrow
	runtime *mocks.MockRuntime
	graph   *mocks.MockGraph
	states  map[domain.Namespace]domain.ArrowState
}

func newLibrary() *library {
	l := &library{arrow: &mocks.MockArrow{}, graph: &mocks.MockGraph{}, states: map[domain.Namespace]domain.ArrowState{}}
	l.runtime = &mocks.MockRuntime{GetStateFn: func(
		_ context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error) {
		return l.states[ns], nil
	}}
	return l
}

func (l *library) deps() *deps {
	return newUC(l.arrow, l.runtime, l.graph).deps
}
