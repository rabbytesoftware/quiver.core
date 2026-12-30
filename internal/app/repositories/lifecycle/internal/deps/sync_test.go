package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestSyncTargetDeps_LandsTheDiffThenSyncsWhatIsPending(t *testing.T) {
	boom := errors.New("boom")
	added := domain.Namespace("github.com/user/new@v1")
	removed := domain.Namespace("github.com/user/old@v1")

	testCases := []struct {
		name       string
		diff       models.DepDiff
		markErr    error
		state      domain.ArrowState
		stateErr   error
		wantMarked bool
		wantSynced bool
		wantErr    error
	}{
		{name: "no change on a ready row syncs nothing", state: domain.ArrowStateReady},
		{
			name:       "a changed target lands pending and syncs it",
			diff:       models.DepDiff{Added: []domain.DependencyEdge{{Namespace: added}}, Removed: []domain.DependencyEdge{{Namespace: removed}}},
			state:      domain.ArrowStateOutdated,
			wantMarked: true,
			wantSynced: true,
		},
		{name: "an outdated row syncs what an earlier attempt left", state: domain.ArrowStateOutdated, wantSynced: true},
		{
			name:       "a change that cannot be recorded fails",
			diff:       models.DepDiff{Added: []domain.DependencyEdge{{Namespace: added}}},
			markErr:    boom,
			wantMarked: true,
			wantErr:    boom,
		},
		{name: "a state that cannot be read fails", stateErr: boom, wantErr: boom},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var marked *domainRuntime.DepSyncInfo
			synced := false
			rt := &mocks.MockRuntime{
				MarkOutdatedFn: func(_ context.Context, _ domain.Namespace, a, r []domain.Namespace) error {
					marked = &domainRuntime.DepSyncInfo{AddedDeps: a, RemovedDeps: r}
					return tc.markErr
				},
				GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
					return tc.state, tc.stateErr
				},
				GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
					synced = true
					return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateOutdated}, nil
				},
			}
			g := &mocks.MockGraph{DiffDepsFn: func(_, _ *domain.Arrow) models.DepDiff { return tc.diff }}
			uc := newUC(&mocks.MockArrow{}, rt, g)

			err := uc.deps.SyncTargetDeps(context.Background(), rollingRow, &domain.Arrow{}, &domain.Arrow{})

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantMarked, marked != nil)
			if tc.wantMarked && tc.markErr == nil {
				assert.Equal(t, []domain.Namespace{added}, marked.AddedDeps)
				assert.Equal(t, []domain.Namespace{removed}, marked.RemovedDeps)
			}
			assert.Equal(t, tc.wantSynced, synced)
		})
	}
}

func TestRuntimeSyncDeps_AddedDepIsItsOwnRow_IsRefused(t *testing.T) {
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{
				Ref:            ns,
				State:          domain.ArrowStateOutdated,
				PendingDepSync: &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{rollingRow.BareNamespace()}},
			}, nil
		},
	}
	a := &mocks.MockArrow{
		AddDependencyFn: func(context.Context, domain.Namespace) (domain.Namespace, error) { return rollingRow, nil },
	}

	err := newUC(a, rt, &mocks.MockGraph{}).syncDeps(context.Background(), rollingRow)

	require.ErrorIs(t, err, apperrors.ErrInvalidManifest)
}

const (
	oldNeed = domain.Namespace("github.com/user/tool@stable")
	newNeed = domain.Namespace("github.com/user/tool@beta")
	anyTool = domain.Namespace("github.com/user/tool")
)

type synced struct {
	pending   *domainRuntime.DepSyncInfo
	naming    map[domain.Namespace][]domain.Namespace
	fails     map[string]error
	outcome   domainRuntime.ExecutionOutcome
	installs  []domain.Namespace
	uninstall []domain.Namespace
}

func (s *synced) harness(
	diff models.DepDiff,
) *harness {
	preferred := oldNeed
	a := &mocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
			if ns.Ref() == "" {
				return preferred, nil
			}
			return ns, s.fails["resolve"]
		},
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
		AddDependencyFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) { return ns, s.fails["add"] },
	}
	rt := &mocks.MockRuntime{
		MarkOutdatedFn: func(_ context.Context, _ domain.Namespace, added, removed []domain.Namespace) error {
			s.pending = &domainRuntime.DepSyncInfo{AddedDeps: added, RemovedDeps: removed}
			return nil
		},
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if ns == newNeed {
				return domain.ArrowStateAbsent, nil
			}
			return domain.ArrowStateOutdated, nil
		},
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateOutdated, PendingDepSync: s.pending}, nil
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ended := make(chan domainRuntime.ArrowRuntime, 1)
			ended <- domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Outcome: s.outcome}}
			return ended, func() {}, nil
		},
		BeginInstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			s.installs = append(s.installs, ns)
			preferred = ns
			return nil
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			s.uninstall = append(s.uninstall, ns)
			return nil
		},
	}
	g := &mocks.MockGraph{
		DiffDepsFn: func(_, _ *domain.Arrow) models.DepDiff { return diff },
		DependentsNamingFn: func(_ context.Context, row domain.Namespace) ([]domain.Namespace, error) {
			return s.naming[row], s.fails["naming "+row.Ref()]
		},
	}
	return newUC(a, rt, g)
}

func otherVersion() models.DepDiff {
	return models.DepDiff{Constrained: []models.ConstrainedDep{{Namespace: anyTool, OldConstraint: "stable", NewConstraint: "beta"}}}
}

func TestSyncTargetDeps_AnotherVersion_IsInstalledAndTheOldOneRetiredAfterTheCommit(
	t *testing.T,
) {
	boom := errors.New("boom")
	needing := []domain.Namespace{"github.com/user/other@v1"}
	testCases := []struct {
		name      string
		selector  string
		naming    map[domain.Namespace][]domain.Namespace
		fails     map[string]error
		isRefused bool
		want      []domain.Namespace
	}{
		{name: "nobody else needs it", selector: "stable", naming: map[domain.Namespace][]domain.Namespace{newNeed: {rollingRow}}, want: []domain.Namespace{oldNeed}},
		{name: "it was needed without a version", naming: map[domain.Namespace][]domain.Namespace{newNeed: {rollingRow}}, want: []domain.Namespace{oldNeed}},
		{name: "the update isn't committed", selector: "stable", isRefused: true},
		{name: "another arrow names it", selector: "stable", naming: map[domain.Namespace][]domain.Namespace{oldNeed: needing}},
		{name: "another arrow takes any version", selector: "stable", naming: map[domain.Namespace][]domain.Namespace{anyTool: needing}},
		{name: "who names it can't be read", selector: "stable", fails: map[string]error{"naming stable": boom}},
		{name: "who takes any can't be read", selector: "stable", fails: map[string]error{"naming ": boom}},
		{name: "it isn't in the library", selector: "stable", fails: map[string]error{"resolve": apperrors.ErrNotFound}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := &synced{naming: tc.naming, fails: tc.fails, outcome: domainRuntime.ExecutionOutcomeSuccess}
			diff := otherVersion()
			diff.Constrained[0].OldConstraint = tc.selector
			uc := s.harness(diff)
			uc.isRefused = tc.isRefused

			require.NoError(t, uc.deps.SyncTargetDeps(t.Context(), rollingRow, &domain.Arrow{}, &domain.Arrow{}))

			assert.Equal(t, []domain.Namespace{newNeed}, s.installs)
			assert.Empty(t, s.uninstall)
			uc.onRuntimeEnded(t.Context(), domainRuntime.ArrowRuntime{Ref: rollingRow, LastReturn: &domainRuntime.Return{Method: domain.MethodUpdate}})
			assert.Equal(t, tc.want, s.uninstall)
		})
	}
}

func TestSyncTargetDeps_TheNewVersionCannotBeInstalled_IsNamed(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		fails    map[string]error
		wantCode string
	}{
		{name: "it can't be fetched", fails: map[string]error{"add": apperrors.ErrFetchFailed}, wantCode: apperrors.CodeFetchFailed},
		{name: "its install fails", wantCode: apperrors.CodeInternal},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := &synced{fails: tc.fails, outcome: domainRuntime.ExecutionOutcomeFailed}
			uc := s.harness(otherVersion())

			err := uc.deps.SyncTargetDeps(t.Context(), rollingRow, &domain.Arrow{}, &domain.Arrow{})

			code, _, detail := apperrors.Describe(err)
			assert.Equal(t, tc.wantCode, code)
			assert.Equal(t, map[string]any{"namespaces": []string{newNeed.String()}}, detail)
			uc.onRuntimeEnded(t.Context(), domainRuntime.ArrowRuntime{Ref: rollingRow, LastReturn: &domainRuntime.Return{Method: domain.MethodUpdate}})
			assert.Empty(t, s.uninstall)
		})
	}
}
