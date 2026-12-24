package installation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	rollingRow = domain.Namespace("github.com/char2cs/crowbar@nightly-latest")
	stableRow  = domain.Namespace("github.com/u/r@stable")
	nightlyRow = domain.Namespace("github.com/u/r@nightly")
	javaNew    = domain.Namespace("github.com/u/java@v21")
	redis      = domain.Namespace("github.com/u/redis@stable")
)

type harness struct {
	*installation
}

func newUC(
	a *mocks.MockArrow,
	rt *mocks.MockRuntime,
	g *mocks.MockGraph,
) *harness {
	return &harness{installation: New(a, rt, g, bracket.NewTargets()).(*installation)}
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
	arrow, runtime, graph, brackets := &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, bracket.NewTargets()

	got := New(arrow, runtime, graph, brackets)

	assert.Equal(t, &installation{
		planner: &planner{orders: &orders{arrow: arrow, runtime: runtime, graph: graph}, brackets: brackets},
		awaiter: &awaiter{runtime: runtime},
		arrow:   arrow,
		runtime: runtime,
		graph:   graph,
	}, got)
}
