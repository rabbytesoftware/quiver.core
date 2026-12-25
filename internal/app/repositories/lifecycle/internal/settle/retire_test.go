package settle

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	gained  = domain.Namespace("github.com/user/new@v1")
	dropped = domain.Namespace("github.com/user/old@v1")
)

type droppingFixture struct {
	arrow   *mocks.MockArrow
	runtime *mocks.MockRuntime
	log     *callLog
	settled []domainRuntime.DepSyncInfo
}

func newDroppingFixture(
	pending domainRuntime.DepSyncInfo,
	broken map[string]error,
) *droppingFixture {
	arrow, runtime, log := commitFixture(broken["moved"] == nil, nil)
	f := &droppingFixture{arrow: arrow, runtime: runtime, log: log}
	get := arrow.GetFn
	arrow.GetFn = func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		if ns == rollingRow && broken["row"] != nil {
			return nil, broken["row"]
		}
		return get(ctx, ns)
	}
	arrow.ListFn = func(context.Context, *bool) ([]models.ArrowView, error) {
		view := models.ArrowView{Versions: []models.VersionView{{Namespace: rollingRow}}}
		return []models.ArrowView{view}, broken["catalog"]
	}
	runtime.GetRuntimeFn = func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{Ref: ns, PendingDepSync: &pending}, broken["runtime"]
	}
	runtime.GetStateFn = func(context.Context, domain.Namespace) (domain.ArrowState, error) {
		return domain.ArrowStateReady, nil
	}
	runtime.BeginUninstallFn = func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
		log.add("uninstall " + ns.String())
		return broken[ns.String()]
	}
	runtime.SettleDepSyncFn = func(_ context.Context, _ domain.Namespace, pending domainRuntime.DepSyncInfo) error {
		f.settled = append(f.settled, pending)
		return broken["settle"]
	}
	return f
}

func TestSettleUpdate_WhatHappensToItsDependencies(
	t *testing.T,
) {
	broken := errors.New("disk full")
	names := []domain.Namespace{gained, dropped}
	inPlace := domainRuntime.DepSyncInfo{KeptDeps: names}
	none := []domain.Namespace{}
	committed := []string{"re-resolve c2", "advance c2"}
	uninstalls := []string{"uninstall " + gained.String(), "uninstall " + dropped.String()}
	tests := []struct {
		name    string
		outcome domainRuntime.ExecutionOutcome
		pending domainRuntime.DepSyncInfo
		broken  map[string]error
		log     [][]string
		settled []domainRuntime.DepSyncInfo
	}{
		{
			name:    "the update is in place",
			outcome: domainRuntime.ExecutionOutcomeSuccess,
			pending: inPlace,
			log:     [][]string{committed, uninstalls, {"reconcile badge"}},
			settled: []domainRuntime.DepSyncInfo{{LeftDeps: none}},
		},
		{
			name:    "its files are in place and its target moved meanwhile",
			outcome: domainRuntime.ExecutionOutcomeSuccess,
			pending: inPlace,
			broken:  map[string]error{"moved": broken},
			log:     [][]string{{"re-resolve c2", "restore c1", "reconcile badge"}},
		},
		{
			name:    "its steps failed",
			outcome: domainRuntime.ExecutionOutcomeFailed,
			pending: domainRuntime.DepSyncInfo{RemovedDeps: names},
			log:     [][]string{{"restore c1"}, uninstalls, {"reconcile badge"}},
			settled: []domainRuntime.DepSyncInfo{{LeftDeps: none}},
		},
		{
			name:    "its steps failed after an update whose commit failed",
			outcome: domainRuntime.ExecutionOutcomeFailed,
			pending: domainRuntime.DepSyncInfo{RemovedDeps: names, KeptDeps: names[:1]},
			log:     [][]string{{"restore c1", "uninstall " + dropped.String(), "reconcile badge"}},
			settled: []domainRuntime.DepSyncInfo{{LeftDeps: none, KeptDeps: names[:1]}},
		},
		{
			name:    "the old version can't be put back",
			outcome: domainRuntime.ExecutionOutcomeFailed,
			pending: domainRuntime.DepSyncInfo{RemovedDeps: names},
			broken:  map[string]error{"row": broken},
			log:     [][]string{{"reconcile badge"}},
		},
		{
			name:    "what it touched can't be read",
			outcome: domainRuntime.ExecutionOutcomeSuccess,
			pending: inPlace,
			broken:  map[string]error{"runtime": broken},
			log:     [][]string{committed, {"reconcile badge"}},
		},
		{
			name:    "one can't be taken away",
			outcome: domainRuntime.ExecutionOutcomeSuccess,
			pending: inPlace,
			broken:  map[string]error{gained.String(): broken},
			log:     [][]string{committed, uninstalls, {"reconcile badge"}},
			settled: []domainRuntime.DepSyncInfo{{LeftDeps: names[:1]}},
		},
		{
			name:    "the end can't be recorded",
			outcome: domainRuntime.ExecutionOutcomeSuccess,
			pending: inPlace,
			broken:  map[string]error{"settle": broken},
			log:     [][]string{committed, uninstalls, {"reconcile badge"}},
			settled: []domainRuntime.DepSyncInfo{{LeftDeps: none}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newDroppingFixture(tt.pending, tt.broken)
			uc := newUC(f.arrow, f.runtime, &mocks.MockGraph{})
			uc.targets.Put(rollingRow, rollingTarget())

			uc.onUpdateEnded(context.Background(), updateEnded(rollingRow, tt.outcome))

			assert.Equal(t, slices.Concat(tt.log...), f.log.all())
			assert.Equal(t, tt.settled, f.settled)
		})
	}
}

func TestRestoreAbandoned_RetiresWhatTheUpdateTouched(
	t *testing.T,
) {
	f := newDroppingFixture(domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{gained, dropped}}, nil)
	uc := newUC(f.arrow, f.runtime, &mocks.MockGraph{})

	uc.settler.RestoreAbandoned(context.Background(), rollingRow)

	assert.Equal(t, []string{
		"restore c1",
		"uninstall " + gained.String(),
		"uninstall " + dropped.String(),
		"reconcile badge",
	}, f.log.all())
	assert.Equal(t, []domainRuntime.DepSyncInfo{{LeftDeps: []domain.Namespace{}}}, f.settled)
}

func TestSettler_UpdateThatCoreCutOff_RetiresWhatItTouched(
	t *testing.T,
) {
	uninstalls := []string{"uninstall " + gained.String(), "uninstall " + dropped.String()}
	restore := func(s *settler) error { return s.RestoreInterrupted(context.Background(), rollingRow) }
	record := func(s *settler) error { return s.Record(context.Background(), rollingRow, rollingTarget()) }
	tests := []struct {
		name      string
		conclude  func(s *settler) error
		manifests Manifests
		want      [][]string
	}{
		{name: "its steps didn't end well", conclude: restore, manifests: &mocks.Manifests{}, want: [][]string{{"restore c1"}, uninstalls}},
		{name: "nothing was put aside, so nothing is known to be back", conclude: restore, manifests: &noManifests{}},
		{name: "its steps ended well", conclude: record, manifests: &mocks.Manifests{}, want: [][]string{{"advance c2"}, uninstalls}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newDroppingFixture(domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{gained, dropped}}, nil)
			uc := newUC(f.arrow, f.runtime, &mocks.MockGraph{})
			uc.settler.manifests = tt.manifests

			require.NoError(t, tt.conclude(uc.settler))

			assert.Equal(t, append(slices.Concat(tt.want...), "reconcile badge"), f.log.all())
		})
	}
}

type noManifests struct {
	mocks.Manifests
}

func (*noManifests) Installed(
	domain.Namespace,
	domain.Available,
) *manifest.Fetched {
	return nil
}
