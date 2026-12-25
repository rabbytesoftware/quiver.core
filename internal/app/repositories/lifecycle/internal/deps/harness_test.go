package deps

import (
	"context"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/dropping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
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

func withdrawNothing(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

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

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	h := &harness{arrow: a, targets: bracket.NewTargets()}
	h.deps = New(
		a, rt, g, h.targets.Open, entrance.New(hold.New(), g), service.New(a, rt, g), h.family(a, rt, g), h.updateEnded,
	).(*deps)
	return h
}

func (h *harness) family(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) Family {
	h.turns = parentturn.New(a, g)
	keeps := keeping.New(keeping.Sources{Marker: a, States: rt, Kinship: g, Library: a, Rows: a, Table: g, HasJob: noJob}, domain.CurrentOS())
	h.removal = removal.New(rt, rt, rt, g, keeps, h.turns, h.withdraw, withdrawNothing)
	return Family{
		Placing: admission.New(a, rt, g, h.turns, domain.CurrentOS()),
		Keeping: keeps,
		Leaving: keeps,
		Removal: h.removal,
		Dropping: dropping.New(dropping.Sources{
			Library: a, Rows: a, Runtime: rt, Names: &mocks.MockRuntimeNames{}, Keeping: keeps, Removal: h.removal, Manifests: &mocks.Manifests{},
		}, domain.CurrentOS()),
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

func libraryOf(
	rows ...domain.Namespace,
) func(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	views := make([]models.ArrowView, len(rows))
	for i, ns := range rows {
		views[i] = models.ArrowView{Versions: []models.VersionView{{Namespace: ns}}}
	}
	return func(
		context.Context,
		*bool,
	) ([]models.ArrowView, error) {
		return views, nil
	}
}

func neededBy(
	parent domain.Namespace,
	dependency domain.Namespace,
) mocks.MockLibrary {
	needing := domain.Arrow{Targets: map[domain.OS]domain.Target{
		domain.CurrentOS(): {Tools: []domain.DependencyEdge{{Namespace: dependency}}},
	}}
	return mocks.MockLibrary{ListFn: func(
		context.Context,
		*bool,
	) ([]models.ArrowView, error) {
		return []models.ArrowView{
			{Versions: []models.VersionView{{Namespace: dependency}}},
			{Versions: []models.VersionView{{Namespace: parent, Metadata: needing}}},
		}, nil
	}}
}

func unreadableLibrary(
	context.Context,
	*bool,
) ([]models.ArrowView, error) {
	return nil, assert.AnError
}

func libraryNaming(
	dependents map[domain.Namespace][]domain.Namespace,
) mocks.MockLibrary {
	named := map[domain.Namespace][]domain.DependencyEdge{}
	for dependency, parents := range dependents {
		for _, parent := range parents {
			named[parent] = append(named[parent], domain.DependencyEdge{Namespace: dependency})
		}
	}
	views := []models.ArrowView{}
	for parent, edges := range named {
		row := domain.Arrow{Targets: map[domain.OS]domain.Target{domain.CurrentOS(): {Tools: edges}}}
		views = append(views, models.ArrowView{Versions: []models.VersionView{{Namespace: parent, Metadata: row}}})
	}
	return mocks.MockLibrary{ListFn: func(
		context.Context,
		*bool,
	) ([]models.ArrowView, error) {
		return views, nil
	}}
}
