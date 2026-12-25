package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
<<<<<<< HEAD
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
=======
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/dropping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const rollingRow = domain.Namespace("github.com/char2cs/crowbar@nightly-latest")

type harness struct {
	arrow        Arrow
	deps         *deps
	targets      bracket.Targets
	turns        *parentturn.ParentTurn
	removal      *removal.Removal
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

<<<<<<< HEAD
func withdrawNothing(
=======
func idle(
>>>>>>> 0bde1c23
	context.Context,
	domain.Namespace,
) error {
	return nil
}

<<<<<<< HEAD
=======
func noJob(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return false, nil
}

func (h *harness) updateEnded(
	_ context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	h.updatesEnded = append(h.updatesEnded, rt)
}

>>>>>>> 0bde1c23
func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := &harness{arrow: a}
<<<<<<< HEAD
	h.deps = New(a, rt, g, bracket.NewTargets(), entrance.New(hold.New(), g), service.New(a, rt, g), h.withdraw, func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		h.updatesEnded = append(h.updatesEnded, rt)
	}).(*deps)
	return h
}

=======
	h.targets = bracket.NewTargets()
	h.deps = New(a, rt, service.New(a, rt, g), h.family(a, rt, g), h.updateEnded).(*deps)
	return h
}

func (h *harness) family(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) Family {
	h.turns = parentturn.New(a, g)
	h.removal = removal.New(rt, rt, rt, g, h.turns, h.withdraw, idle)
	accepting := admission.New(a, rt, g, h.turns, domain.CurrentOS())
	keeps := keeping.New(keeping.Sources{Marker: a, States: rt, Kinship: g, Library: a, HasJob: noJob}, domain.CurrentOS())
	return Family{
		Brackets: h.targets,
		Plans:    g,
		Needs:    g,
		Choosing: accepting,
		Joining:  accepting,
		Keeping:  keeps,
		Removal:  h.removal,
		Leaving:  rt,
		Dropping: dropping.New(dropping.Sources{Library: a, Rows: a, Runtime: rt, Names: &mocks.MockRuntimeNames{}, Keeping: keeps, Removal: h.removal}, domain.CurrentOS()),
	}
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

>>>>>>> 0bde1c23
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

<<<<<<< HEAD
func newLibrary() *library {
	l := &library{arrow: &mocks.MockArrow{}, graph: &mocks.MockGraph{}, states: map[domain.Namespace]domain.ArrowState{}}
	l.runtime = &mocks.MockRuntime{GetStateFn: func(
		_ context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error) {
		return l.states[ns], nil
	}}
	return l
=======
func (h *harness) syncDeps(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return h.deps.syncDeps(ctx, downloadjob.Job{Namespace: ns}, &domain.Arrow{})
>>>>>>> 0bde1c23
}

func (l *library) deps() *deps {
	return newUC(l.arrow, l.runtime, l.graph).deps
}
