package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	declaredCommitDep   = domain.Namespace("github.com/user/dep@ABCDEF1")
	cataloguedCommitDep = domain.Namespace("github.com/user/dep@abcdef1")
)

type orphans struct {
	catalogued  map[domain.Namespace]domain.Namespace
	state       domain.ArrowState
	dependents  map[domain.Namespace][]domain.Namespace
	uninstalled []domain.Namespace
	stopped     []domain.Namespace
}

func (o *orphans) deps(
	plan models.Plan,
) *harness {
	arrow := &mocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, declared domain.Namespace) (domain.Namespace, error) {
			row, isKnown := o.catalogued[declared]
			if !isKnown {
				return "", apperrors.ErrNotFound
			}
			return row, nil
		},
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	runtime := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return o.state, nil },
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			o.uninstalled = append(o.uninstalled, ns)
			return nil
		},
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			o.stopped = append(o.stopped, ns)
			return nil
		},
	}
	graph := &mocks.MockGraph{
		ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) { return plan, nil },
		GetDependentsFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
			return o.dependents[ns], nil
		},
	}
	return newUC(arrow, runtime, graph)
}

func TestRuntimeOnUninstallEnded_JudgesTheRowTheNameMeans(
	t *testing.T,
) {
	tests := []struct {
		name     string
		given    orphans
		declared domain.Namespace
		want     []domain.Namespace
	}{
		{
			name: "a commit in another case",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{declaredCommitDep: cataloguedCommitDep},
				dependents: map[domain.Namespace][]domain.Namespace{cataloguedCommitDep: {rollingRow}},
			},
			declared: declaredCommitDep,
			want:     []domain.Namespace{cataloguedCommitDep},
		},
		{
			name: "another version is needed",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld},
				dependents: map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
			},
			declared: javaOld,
			want:     []domain.Namespace{javaOld},
		},
		{
			name: "this version is needed",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld},
				dependents: map[domain.Namespace][]domain.Namespace{javaOld: {rollingRow, redis}},
			},
			declared: javaOld,
		},
		{
			name: "named without a version, another arrow uses the same one",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld.BareNamespace(): javaNew},
				dependents: map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
			},
			declared: javaOld.BareNamespace(),
		},
		{name: "no row", declared: javaOld},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.given.state = domain.ArrowStateReady
			uc := tt.given.deps(models.Plan{{Namespace: tt.declared, Type: domain.ToolDep}})

			uc.onUninstallEnded(context.Background(), domainRuntime.ArrowRuntime{Ref: rollingRow})

			assert.Equal(t, tt.want, tt.given.uninstalled)
		})
	}
}

func TestRuntimeOnStopEnded_JudgesTheRowTheNameMeans(
	t *testing.T,
) {
	tests := []struct {
		name     string
		given    orphans
		declared domain.Namespace
		want     []domain.Namespace
	}{
		{
			name: "another version is needed",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld},
				dependents: map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
			},
			declared: javaOld,
			want:     []domain.Namespace{javaOld},
		},
		{
			name: "this version is needed",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld},
				dependents: map[domain.Namespace][]domain.Namespace{javaOld: {rollingRow, redis}},
			},
			declared: javaOld,
		},
		{
			name: "named without a version",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld.BareNamespace(): javaNew},
				dependents: map[domain.Namespace][]domain.Namespace{javaNew: {rollingRow}},
			},
			declared: javaOld.BareNamespace(),
			want:     []domain.Namespace{javaNew},
		},
		{name: "no row", declared: javaOld},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.given.state = domain.ArrowStateRunning
			uc := tt.given.deps(models.Plan{{Namespace: tt.declared, Type: domain.ServiceDep}})

			uc.deps.onStopEnded(context.Background(), domainRuntime.ArrowRuntime{Ref: rollingRow})

			assert.Equal(t, tt.want, tt.given.stopped)
		})
	}
}

func TestRuntimeOnUninstallEnded_TakesWhatAnUpdateLeftToo(
	t *testing.T,
) {
	given := orphans{
		catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld, javaNew: javaNew, redis: redis, steam: steam},
		dependents: map[domain.Namespace][]domain.Namespace{steam: {stableRow}},
		state:      domain.ArrowStateReady,
	}
	uc := given.deps(models.Plan{{Namespace: redis, Type: domain.ToolDep}})

	uc.onUninstallEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref: rollingRow,
		PendingDepSync: &domainRuntime.DepSyncInfo{
			RemovedDeps: []domain.Namespace{redis, steam},
			LeftDeps:    []domain.Namespace{javaOld},
			KeptDeps:    []domain.Namespace{javaNew},
		},
	})

	assert.Equal(t, []domain.Namespace{javaOld, javaNew, redis}, given.uninstalled)
}
