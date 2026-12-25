package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func orphanFixture(
	parent domain.Namespace,
	pending *domainRuntime.DepSyncInfo,
) (*harness, *[]domain.Namespace) {
	var uninstalled []domain.Namespace
	a := &mocks.MockArrow{
		MockLibrary: mocks.MockLibrary{ListFn: libraryOf(cataloguedCommitDep)},
		ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
			if ns == declaredCommitDep {
				return cataloguedCommitDep, nil
			}
			return ns, nil
		},
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	rt := &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == cataloguedCommitDep {
				return domain.ArrowStateReady, nil
			}
			return "", nil
		},
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateOutdated, PendingDepSync: pending}, nil
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			uninstalled = append(uninstalled, ns)
			return nil
		},
	}
	g := &mocks.MockGraph{
		ResolveFn: func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
			if ns == parent {
				return models.Plan{{Namespace: declaredCommitDep, Type: domain.ToolDep}}, nil
			}
			return nil, nil
		},
	}
	return newUC(a, rt, g), &uninstalled
}

func TestRuntimeSyncDeps_RemovedCommitDepInAnotherCase_IsOnlyMarked(
	t *testing.T,
) {
	uc, uninstalled := orphanFixture(rollingRow, &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{declaredCommitDep}})
	marked := []domain.Namespace{}
	uc.arrow.(*mocks.MockArrow).MarkDroppedFn = func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		marked = append(marked, ns)
		return nil
	}

	require.NoError(t, uc.syncDeps(context.Background(), rollingRow))

	assert.Equal(t, []domain.Namespace{cataloguedCommitDep}, marked)
	assert.Empty(t, *uninstalled)
}

func TestRuntimeOnUninstallEnded_CommitDepInAnotherCase_IsUninstalled(
	t *testing.T,
) {
	uc, uninstalled := orphanFixture(rollingRow, nil)

	uc.onUninstallEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref:        rollingRow,
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	})

	assert.Equal(t, []domain.Namespace{cataloguedCommitDep}, *uninstalled)
}

func uncatalogued(
	context.Context,
	domain.Namespace,
) (domain.Namespace, error) {
	return "", apperrors.ErrNotFound
}

func TestRuntimeOrphanChecks_UncataloguedDep_RetireNothing(
	t *testing.T,
) {
	testCases := []struct {
		name string
		run  func(*harness)
	}{
		{name: "dropped by a target", run: func(uc *harness) {
			require.NoError(t, uc.syncDeps(context.Background(), rollingRow))
		}},
		{name: "dependent uninstalled", run: func(uc *harness) {
			uc.onUninstallEnded(context.Background(), domainRuntime.ArrowRuntime{
				Ref:        rollingRow,
				LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
			})
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			uc, uninstalled := orphanFixture(rollingRow, &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{declaredCommitDep}})
			uc.arrow.(*mocks.MockArrow).ResolveCataloguedFn = uncatalogued

			tc.run(uc)

			assert.Empty(t, *uninstalled)
		})
	}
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
