package installation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/awaiting"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/placing"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	rollingRow = domain.Namespace("github.com/char2cs/crowbar@nightly-latest")
	stableRow  = domain.Namespace("github.com/u/r@stable")
	nightlyRow = domain.Namespace("github.com/u/r@nightly")
	javaNew    = domain.Namespace("github.com/u/java@v21")
	redis      = domain.Namespace("github.com/u/redis@stable")
)

const (
	knownDep   = domain.Namespace("github.com/user/known@v1")
	readyDep   = domain.Namespace("github.com/user/ready@v1")
	unknownDep = domain.Namespace("github.com/user/unknown")
)

var (
	recordedAt     = domain.Resolved{Ref: "nightly-latest", Commit: "c1"}
	recordedTarget = domain.Available{Ref: "nightly-latest", Commit: "c1"}
)

type library struct {
	arrow   *mocks.MockArrow
	runtime *mocks.MockRuntime
	graph   *mocks.MockGraph
	states  map[domain.Namespace]domain.ArrowState
}

func newLibrary() *library {
	l := &library{states: map[domain.Namespace]domain.ArrowState{readyDep: domain.ArrowStateReady}}
	l.arrow = &mocks.MockArrow{
		ExistsFn: func(_ context.Context, ns domain.Namespace) (bool, error) { return ns != unknownDep, nil },
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, Resolved: recordedAt}, nil
		},
		ResolveManifestFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns + "@stable"}, nil
		},
	}
	l.runtime = &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) { return l.states[ns], nil },
	}
	l.graph = &mocks.MockGraph{ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) {
		return models.Plan{{Namespace: knownDep}, {Namespace: readyDep}, {Namespace: unknownDep}}, nil
	}}
	return l
}

func (l *library) installation() *installation {
	return newUC(l.arrow, l.runtime, l.graph).installation
}

func installJob() downloadjob.Job {
	return downloadjob.Job{
		ID: "job-1", Namespace: rollingRow, Verb: downloadjob.VerbInstall, Holding: "/held",
		Target: recordedTarget, Variables: map[string]string{"PORT": "1"},
	}
}

func failingFor(
	unreadable domain.Namespace,
) func(
	context.Context,
	domain.Namespace,
) (domain.ArrowState, error) {
	return func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
		if ns == unreadable {
			return "", assert.AnError
		}
		return domain.ArrowStateAbsent, nil
	}
}

func endedWith(
	outcome domainRuntime.ExecutionOutcome,
) func(
	context.Context,
	domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	return func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
		ch := make(chan domainRuntime.ArrowRuntime, 1)
		ch <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Method: domain.MethodInstall, Outcome: outcome}}
		return ch, func() {}, nil
	}
}

type harness struct {
	*installation
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	return newFamilyUC(a, rt, g, &placements{}, &heldLook{})
}

func newFamilyUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
	family placing.Family,
	dropping Dropping,
) *harness {
	opened := New(a, rt, g, bracket.NewTargets().Open, entrance.New(hold.New(), g), family, dropping)
	return &harness{installation: opened.(*installation)}
}

func (h *harness) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	if err := h.MarkWanted(ctx, ns); err != nil {
		return false, err
	}
	target, needed, err := h.PlanInstall(ctx, ns, vars)
	if err != nil || !needed {
		return false, err
	}
	job := downloadjob.Job{Namespace: ns, Verb: downloadjob.VerbInstall, Target: target, Variables: vars}
	if err := h.CarryOut(ctx, job); err != nil {
		return false, err
	}
	return true, nil
}

func TestNew_EveryPartReadsTheSameRepositories(
	t *testing.T,
) {
	arrow, runtime, graph, looking := &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, &heldLook{}
	entered := entrance.New(hold.New(), graph)

	got := New(arrow, runtime, graph, bracket.NewTargets().Open, entered, &placements{}, looking).(*installation)

	assert.Equal(t, order.NewListing(arrow, runtime, graph), got.Listing)
	assert.Equal(t, awaiting.NewAwaiter(runtime), got.Awaiter)
	assert.Equal(t, []any{arrow, runtime, graph, entered, looking}, []any{got.arrow, got.runtime, got.graph, got.entrance, got.dropping})
}
