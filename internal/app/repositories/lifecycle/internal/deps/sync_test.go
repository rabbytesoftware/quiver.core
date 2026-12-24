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
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

type syncing struct {
	pending     *domainRuntime.DepSyncInfo
	diff        models.DepDiff
	declared    []domain.Namespace
	plans       map[domain.Namespace]models.Plan
	installed   []domain.Namespace
	runtimeErr  error
	markErr     error
	addErr      error
	resolveErr  error
	stateErr    error
	installErr  error
	startErr    error
	resolvedErr error

	marked []domainRuntime.DepSyncInfo
	log    []string
}

func (s *syncing) deps() *deps {
	arrow := &mocks.MockArrow{
		AddDependencyFn: func(_ context.Context, declared domain.Namespace) (domain.Namespace, error) {
			if declared.Ref() != "" {
				return declared, s.addErr
			}
			return declared.WithRef(rollingRow.Ref()), s.addErr
		},
	}
	runtime := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, PendingDepSync: s.pending}, s.runtimeErr
		},
		MarkOutdatedFn: func(_ context.Context, _ domain.Namespace, added, removed []domain.Namespace) error {
			s.marked = append(s.marked, domainRuntime.DepSyncInfo{AddedDeps: added, RemovedDeps: removed})
			return s.markErr
		},
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			for _, installed := range s.installed {
				if installed == ns {
					return domain.ArrowStateReady, s.stateErr
				}
			}
			return domain.ArrowStateAbsent, s.stateErr
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ended := make(chan domainRuntime.ArrowRuntime, 1)
			ended <- domainRuntime.ArrowRuntime{}
			return ended, func() {}, nil
		},
		BeginInstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			s.log = append(s.log, "install "+ns.String())
			s.installed = append(s.installed, ns)
			return s.installErr
		},
		BeginExecutionFn: func(_ context.Context, ns domain.Namespace, _ string, _ map[string]string) error {
			s.log = append(s.log, "start "+ns.String())
			return s.startErr
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			s.log = append(s.log, "uninstall "+ns.String())
			return nil
		},
	}
	graph := &mocks.MockGraph{
		DiffDepsFn: func(_, _ *domain.Arrow) models.DepDiff { return s.diff },
		DeclaredFn: func(*domain.Arrow) []domain.Namespace { return s.declared },
		ResolveFn: func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
			if ns == rollingRow {
				return s.plans[ns], s.resolveErr
			}
			return s.plans[ns], s.resolvedErr
		},
	}
	return newUC(arrow, runtime, graph).deps
}

func TestSyncTargetDeps(
	t *testing.T,
) {
	tests := []struct {
		name   string
		given  syncing
		marked []domainRuntime.DepSyncInfo
		log    []string
	}{
		{name: "nothing changes"},
		{
			name:  "nothing changes, and an earlier update left nothing",
			given: syncing{pending: &domainRuntime.DepSyncInfo{}},
		},
		{
			name: "one more, one less: the dropped one stays until the update is done",
			given: syncing{
				diff:     models.DepDiff{Added: []domain.Namespace{redis}, Removed: []domain.Namespace{javaOld}},
				declared: []domain.Namespace{redis},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{redis}, RemovedDeps: []domain.Namespace{javaOld}}},
			log:    []string{"install " + redis.String()},
		},
		{
			name: "a service is started once all are installed",
			given: syncing{
				diff:     models.DepDiff{Added: []domain.Namespace{redis, javaNew}},
				declared: []domain.Namespace{redis, javaNew, steam},
				plans: map[domain.Namespace]models.Plan{rollingRow: {
					{Namespace: steam, Type: domain.ServiceDep},
					{Namespace: redis, Type: domain.ServiceDep},
					{Namespace: javaNew, Type: domain.ToolDep},
				}},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{javaNew, redis}}},
			log:    []string{"install " + javaNew.String(), "install " + redis.String(), "start " + redis.String()},
		},
		{
			name: "what the added one needs goes first",
			given: syncing{
				diff:     models.DepDiff{Added: []domain.Namespace{redis}},
				declared: []domain.Namespace{redis},
				plans:    map[domain.Namespace]models.Plan{redis: {{Namespace: steam, Type: domain.ToolDep}}},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{redis}}},
			log:    []string{"install " + steam.String(), "install " + redis.String()},
		},
		{
			name: "an added one that is there already",
			given: syncing{
				diff:      models.DepDiff{Added: []domain.Namespace{redis}},
				declared:  []domain.Namespace{redis},
				installed: []domain.Namespace{redis},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{redis}}},
		},
		{
			name: "what an earlier update left is judged by this target",
			given: syncing{
				pending: &domainRuntime.DepSyncInfo{
					AddedDeps:   []domain.Namespace{redis, javaNew},
					RemovedDeps: []domain.Namespace{steam},
					LeftDeps:    []domain.Namespace{javaOld},
				},
				declared: []domain.Namespace{redis, steam},
			},
			marked: []domainRuntime.DepSyncInfo{{
				AddedDeps:   []domain.Namespace{redis},
				RemovedDeps: []domain.Namespace{javaOld, javaNew},
			}},
			log: []string{"install " + redis.String()},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.given.deps().SyncTargetDeps(context.Background(), rollingRow, &domain.Arrow{}, &domain.Arrow{})

			require.NoError(t, err)
			assert.Equal(t, tt.marked, tt.given.marked)
			assert.Equal(t, tt.log, tt.given.log)
		})
	}
}

func TestSyncTargetDeps_Failures(
	t *testing.T,
) {
	broken := errors.New("disk full")
	service := map[domain.Namespace]models.Plan{rollingRow: {{Namespace: redis, Type: domain.ServiceDep}}}
	tests := []struct {
		name    string
		given   syncing
		added   domain.Namespace
		wantErr error
	}{
		{name: "what an earlier update left can't be read", given: syncing{runtimeErr: broken}, added: redis, wantErr: broken},
		{name: "the change can't be recorded", given: syncing{markErr: broken}, added: redis, wantErr: broken},
		{name: "one can't be added", given: syncing{addErr: broken}, added: redis, wantErr: broken},
		{name: "the arrow itself", added: rollingRow.BareNamespace(), wantErr: apperrors.ErrInvalidManifest},
		{
			name:    "a circle",
			given:   syncing{resolveErr: &deptree.CycleError{Path: []domain.Namespace{rollingRow, redis, rollingRow}}},
			added:   redis,
			wantErr: apperrors.ErrInvalidManifest,
		},
		{name: "a plan that can't be made", given: syncing{resolveErr: broken}, added: redis, wantErr: broken},
		{name: "what the added one needs can't be read", given: syncing{resolvedErr: broken}, added: redis, wantErr: broken},
		{name: "a state that can't be read", given: syncing{stateErr: broken}, added: redis, wantErr: broken},
		{name: "one can't be installed", given: syncing{installErr: broken}, added: redis, wantErr: broken},
		{name: "a service can't be started", given: syncing{plans: service, startErr: broken}, added: redis, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.given.diff.Added = []domain.Namespace{tt.added}
			tt.given.declared = []domain.Namespace{tt.added}

			err := tt.given.deps().SyncTargetDeps(context.Background(), rollingRow, &domain.Arrow{}, &domain.Arrow{})

			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}
