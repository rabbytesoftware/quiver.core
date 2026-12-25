package versioncheck_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/door"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/versioncheck"
	runtimeRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func newCheck(
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	setOutdated func(ctx context.Context, ns domain.Namespace, outdated bool) error,
) versioncheck.VersionCheck {
	badge := versioncheck.NewBadge(axArrow, setOutdated)
	advancer := advance.New(r, axArrow, nil, nil, nil, badge.Sync, door.New(), nil)
	return versioncheck.New(r, axArrow, advancer, badge, nil, time.Now)
}

func withInstalled(
	r *arrowStoreMocks.MockCQRS,
	ns domain.Namespace,
) *arrowStoreMocks.MockCQRS {
	row := models.VersionView{Namespace: ns, Metadata: domain.Arrow{InstalledAt: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}}
	r.ListFn = func(context.Context, *bool) ([]models.ArrowView, error) {
		return []models.ArrowView{{Versions: []models.VersionView{row}}}, nil
	}
	r.NeedsVersionCheckFn = func(context.Context, domain.Namespace, time.Time) (bool, error) { return true, nil }
	return r
}

func newTestAsynxArrow(
	t *testing.T,
) asynx.Asynx[domain.Arrow] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domain.Arrow]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	return ax
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

type addArrowCommand struct {
	ns            domain.Namespace
	userInstalled bool
}

func (c addArrowCommand) AggregateID() string { return c.ns.String() }

func (c addArrowCommand) EventName() string { return "arrow.added." + c.ns.String() }

func (c addArrowCommand) ShouldSnapshot() bool { return true }

func (c addArrowCommand) Validate(
	current *domain.Arrow,
) error {
	if current != nil {
		return asynxModels.ErrValidation
	}
	return nil
}

func (c addArrowCommand) EmitEvent(
	_ *domain.Arrow,
) domain.Arrow {
	return domain.Arrow{Namespace: c.ns, UserInstalled: c.userInstalled}
}

func addArrowCmd(
	ns domain.Namespace,
) asynxModels.Command[domain.Arrow] {
	return addArrowCommand{ns: ns, userInstalled: false}
}

func newTestAsynxRuntime(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func seedSelectorRow(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
	kind domain.SelectorKind,
	resolved domain.Resolved,
) {
	t.Helper()
	_, err := axArrow.SendWait(context.Background(), arrowcmds.AddArrow{
		Namespace:     ns,
		ArrowMeta:     domain.ArrowMeta{Name: "Old"},
		DirectInstall: true,
		SelectorKind:  kind,
		Resolved:      resolved,
	})
	require.NoError(t, err)
}

func stableNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@stable")
}

func TestCheckVersionNow_LaunchesBackgroundCheckThatLands(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	var needsCalled atomic.Bool
	r := &arrowStoreMocks.MockCQRS{
		NeedsVersionCheckFn: func(context.Context, domain.Namespace, time.Time) (bool, error) {
			needsCalled.Store(true)
			return false, nil
		},
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return &domain.Available{Ref: "v2.0.0", Commit: "c2"}, true
		},
	}
	landed := make(chan bool)
	check := newCheck(r, axArrow, func(_ context.Context, _ domain.Namespace, outdated bool) error {
		landed <- outdated
		return nil
	})

	check.CheckVersionNow(context.Background(), ns)

	assert.True(t, <-landed)
	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, &domain.Available{Ref: "v2.0.0", Commit: "c2"}, got.Available)
	assert.False(t, needsCalled.Load(), "CheckVersionNow must bypass the TTL claim entirely, not just satisfy it")
}

func TestCheckVersionNow_SeedsFromLiveAggregate_NotTheReadModel(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)
	advanced := domain.Resolved{Ref: "v1.1.0", Commit: "c11", Fingerprint: "c11"}
	_, err = axArrow.SendWait(context.Background(), arrowcmds.AdvanceArrow{Namespace: ns, Resolved: advanced})
	require.NoError(t, err)

	judged := make(chan domain.Resolved, 1)
	r := &arrowStoreMocks.MockCQRS{
		GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) {
			t.Fatal("CheckVersionNow must seed from axArrow, not the read model")
			return nil, nil
		},
		CheckDriftFn: func(_ context.Context, arrow domain.Arrow) (*domain.Available, bool) {
			judged <- arrow.Resolved
			return nil, true
		},
	}
	check := newCheck(r, axArrow, nil)

	check.CheckVersionNow(context.Background(), ns)

	assert.Equal(t, advanced, <-judged)
}

func TestCheckVersionNow_AggregateGone_NoOp(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			t.Errorf("CheckDrift must not run when the aggregate does not exist")
			return nil, false
		},
	}
	check := newCheck(r, axArrow, nil)

	assert.NotPanics(t, func() {
		check.CheckVersionNow(context.Background(), ns)
	})
}

func TestCheckInstalledVersions_DriftFound_RecordsAvailable(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return &domain.Available{Ref: "v2.0.0", Commit: "c2"}, true
		},
	}
	check := newCheck(withInstalled(r, ns), axArrow, nil)

	check.CheckInstalledVersions(context.Background())

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, &domain.Available{Ref: "v2.0.0", Commit: "c2"}, got.Available)
}

func TestCheckInstalledVersions_BackToCurrent_ClearsAvailable(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)
	_, err = axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{
		Namespace: ns,
		Available: &domain.Available{Ref: "v2.0.0", Commit: "c2"},
	})
	require.NoError(t, err)

	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return nil, true
		},
	}
	check := newCheck(withInstalled(r, ns), axArrow, nil)

	check.CheckInstalledVersions(context.Background())

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Nil(t, got.Available)
}

func TestCheckInstalledVersions_SameAnswer_SendsNoCommand(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		existing  *domain.Available
		available *domain.Available
	}{
		{name: "still current"},
		{
			name:      "still behind the same target",
			existing:  &domain.Available{Ref: "v2.0.0", Commit: "c2"},
			available: &domain.Available{Ref: "v2.0.0", Commit: "c2"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			ns := testNs()
			_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
			require.NoError(t, err)
			recordExisting(t, axArrow, ns, tc.existing)
			fired := countAvailableChecked(t, axArrow)

			r := &arrowStoreMocks.MockCQRS{CheckDriftFn: driftIs(tc.available)}
			check := newCheck(withInstalled(r, ns), axArrow, nil)

			check.CheckInstalledVersions(context.Background())
			axArrow.WaitPublish()

			assert.Equal(t, int32(0), fired.Load())
		})
	}
}

func recordExisting(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
	existing *domain.Available,
) {
	t.Helper()
	if existing == nil {
		return
	}
	_, err := axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{Namespace: ns, Available: existing})
	require.NoError(t, err)
}

func countAvailableChecked(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
) *atomic.Int32 {
	t.Helper()
	var fired atomic.Int32
	_, err := axArrow.Subscribe(asynx.Topic("arrow.available_checked.*"), func(
		context.Context,
		asynxModels.Event[domain.Arrow],
	) {
		fired.Add(1)
	})
	require.NoError(t, err)
	return &fired
}

func driftIs(
	available *domain.Available,
) func(context.Context, domain.Arrow) (*domain.Available, bool) {
	return func(context.Context, domain.Arrow) (*domain.Available, bool) { return available, true }
}

func TestCheckInstalledVersions_TargetMovedAgain_RecordsTheNewTarget(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)
	_, err = axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{
		Namespace: ns,
		Available: &domain.Available{Ref: "nightly", Commit: "c1"},
	})
	require.NoError(t, err)

	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return &domain.Available{Ref: "nightly", Commit: "c2"}, true
		},
	}
	check := newCheck(withInstalled(r, ns), axArrow, nil)

	check.CheckInstalledVersions(context.Background())

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, &domain.Available{Ref: "nightly", Commit: "c2"}, got.Available)
}

func TestCheckInstalledVersions_RecordFails_SyncsFromTheRow(
	t *testing.T,
) {
	ns := testNs()
	axArrow := &arrowMocks.AsynxArrow{
		GetFn: func(context.Context, string) (domain.Arrow, error) {
			return domain.Arrow{Namespace: ns}, nil
		},
		SendWaitFn: func(context.Context, asynxModels.Command[domain.Arrow]) (asynxModels.Event[domain.Arrow], error) {
			return asynxModels.Event[domain.Arrow]{}, errors.New("event store down")
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return &domain.Available{Ref: "v2.0.0", Commit: "c2"}, true
		},
	}
	var synced []bool
	check := newCheck(withInstalled(r, ns), axArrow, func(_ context.Context, _ domain.Namespace, outdated bool) error {
		synced = append(synced, outdated)
		return nil
	})

	check.CheckInstalledVersions(context.Background())

	assert.Equal(t, []bool{false}, synced, "the badge follows the row, which recorded nothing")
}

func TestCheckInstalledVersions_ResolutionFailed_AbortsSilently(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)
	_, err = axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{
		Namespace: ns,
		Available: &domain.Available{Ref: "v2.0.0", Commit: "c2"},
	})
	require.NoError(t, err)

	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return nil, false
		},
	}
	check := newCheck(withInstalled(r, ns), axArrow, nil)

	check.CheckInstalledVersions(context.Background())

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, &domain.Available{Ref: "v2.0.0", Commit: "c2"}, got.Available)
}

func driftingCheck(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	available *domain.Available,
) versioncheck.VersionCheck {
	t.Helper()
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return available, true
		},
	}
	return newCheck(withInstalled(r, testNs()), axArrow, runtimeRepo.SetVersionOutdated(axRuntime))
}

func ahead() *domain.Available {
	return &domain.Available{Ref: "v2.0.0", Commit: "c2"}
}

func seedCatalogued(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
) domain.Arrow {
	t.Helper()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)
	arrow, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	return arrow
}

func runtimeState(
	t *testing.T,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) domain.ArrowState {
	t.Helper()
	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	return got.State
}

func TestCheckInstalledVersions_DriftFound_TransitionsRuntimeToOutdated(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)
	require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(context.Background(), ns))

	check := driftingCheck(t, axArrow, axRuntime, ahead())
	check.CheckInstalledVersions(context.Background())

	assert.Equal(t, domain.ArrowStateOutdated, runtimeState(t, axRuntime, ns),
		"the badge reads State, so State is what has to move")

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, ahead(), got.Available, "the catalog record must still be written too")
}

func TestCheckInstalledVersions_NoDrift_LeavesRuntimeReady(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)
	require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(context.Background(), ns))

	check := driftingCheck(t, axArrow, axRuntime, nil)
	check.CheckInstalledVersions(context.Background())

	assert.Equal(t, domain.ArrowStateReady, runtimeState(t, axRuntime, ns))
}

func TestCheckInstalledVersions_DriftResolved_TransitionsRuntimeBackToReady(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)
	require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(context.Background(), ns))

	driftingCheck(t, axArrow, axRuntime, ahead()).CheckInstalledVersions(context.Background())
	require.Equal(t, domain.ArrowStateOutdated, runtimeState(t, axRuntime, ns))

	driftingCheck(t, axArrow, axRuntime, nil).CheckInstalledVersions(context.Background())

	assert.Equal(t, domain.ArrowStateReady, runtimeState(t, axRuntime, ns))

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Nil(t, got.Available, "the catalog record reverses too, as it always did")
}

func TestCheckInstalledVersions_AnswerUnchanged_StillReconcilesRuntime(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)
	require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(context.Background(), ns))

	_, err := axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{
		Namespace: ns,
		Available: ahead(),
	})
	require.NoError(t, err)
	require.Equal(t, domain.ArrowStateReady, runtimeState(t, axRuntime, ns))

	check := driftingCheck(t, axArrow, axRuntime, ahead())
	check.CheckInstalledVersions(context.Background())

	assert.Equal(t, domain.ArrowStateOutdated, runtimeState(t, axRuntime, ns),
		"a check that reconfirms the catalog's answer must still repair the runtime")
}

func TestCheckInstalledVersions_RuntimeUnknown_CreatesNone(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)

	check := driftingCheck(t, axArrow, axRuntime, ahead())
	check.CheckInstalledVersions(context.Background())

	exists, err := axRuntime.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, exists)

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, ahead(), got.Available, "the catalog record is still worth writing")
}

func TestCheckInstalledVersions_SyncNotWired_StillRecordsOnCatalog(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)

	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return ahead(), true
		},
	}
	check := newCheck(withInstalled(r, ns), axArrow, nil)

	check.CheckInstalledVersions(context.Background())

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, ahead(), got.Available)
}

func TestCheckInstalledVersions_SyncFails_CatalogRecordStillWritten(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)

	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return ahead(), true
		},
	}
	check := newCheck(withInstalled(r, ns), axArrow, func(context.Context, domain.Namespace, bool) error {
		return errors.New("runtime store down")
	})

	check.CheckInstalledVersions(context.Background())

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, ahead(), got.Available)
}

func TestCheckInstalledVersions_ResolutionFailed_DoesNotTouchRuntime(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	seedCatalogued(t, axArrow, ns)
	require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(context.Background(), ns))

	driftingCheck(t, axArrow, axRuntime, ahead()).CheckInstalledVersions(context.Background())
	require.Equal(t, domain.ArrowStateOutdated, runtimeState(t, axRuntime, ns))

	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return nil, false
		},
	}
	failing := newCheck(withInstalled(r, ns), axArrow, runtimeRepo.SetVersionOutdated(axRuntime))
	failing.CheckInstalledVersions(context.Background())

	assert.Equal(t, domain.ArrowStateOutdated, runtimeState(t, axRuntime, ns))
}

func TestCheckInstalledVersions(
	t *testing.T,
) {
	installed := domain.Namespace("github.com/user/installed@stable")
	claimedElsewhere := domain.Namespace("github.com/user/recent@stable")
	catalogued := domain.Namespace("github.com/user/catalogued@stable")
	at := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	views := []models.ArrowView{
		{Versions: []models.VersionView{
			{Namespace: installed, Metadata: domain.Arrow{InstalledAt: at}},
			{Namespace: catalogued},
		}},
		{Versions: []models.VersionView{{Namespace: claimedElsewhere, Metadata: domain.Arrow{InstalledAt: at}}}},
	}

	testCases := []struct {
		name    string
		listErr error
		cancel  bool
		want    []domain.Namespace
	}{
		{name: "every installed row whose claim is won", want: []domain.Namespace{installed}},
		{name: "the catalog cannot be listed", listErr: errors.New("db closed"), want: nil},
		{name: "a stopped sweep checks nothing", cancel: true, want: nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			seedCatalogued(t, axArrow, installed)
			seedCatalogued(t, axArrow, claimedElsewhere)
			seedCatalogued(t, axArrow, catalogued)
			var checked []domain.Namespace
			r := recordingChecks(&checked, claimedElsewhere)
			r.ListFn = listing(views, tc.listErr)
			check := newCheck(r, axArrow, nil)

			check.CheckInstalledVersions(sweepContext(t, tc.cancel))

			assert.Equal(t, tc.want, checked)
		})
	}
}

func recordingChecks(
	checked *[]domain.Namespace,
	claimedElsewhere domain.Namespace,
) *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{
		NeedsVersionCheckFn: func(_ context.Context, ns domain.Namespace, _ time.Time) (bool, error) {
			return ns != claimedElsewhere, nil
		},
		CheckDriftFn: func(_ context.Context, a domain.Arrow) (*domain.Available, bool) {
			*checked = append(*checked, a.Namespace)
			return nil, true
		},
	}
}

func listing(
	views []models.ArrowView,
	err error,
) func(context.Context, *bool) ([]models.ArrowView, error) {
	return func(context.Context, *bool) ([]models.ArrowView, error) { return views, err }
}

func sweepContext(
	t *testing.T,
	stopped bool,
) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if stopped {
		cancel()
	}
	return ctx
}

func TestCheckInstalledVersions_RowGoneSinceListing_IsSkipped(
	t *testing.T,
) {
	gone := domain.Namespace("github.com/user/gone@stable")
	checks := 0
	r := &arrowStoreMocks.MockCQRS{
		ListFn: func(context.Context, *bool) ([]models.ArrowView, error) {
			return []models.ArrowView{{Versions: []models.VersionView{{Namespace: gone, Metadata: domain.Arrow{InstalledAt: time.Now()}}}}}, nil
		},
		NeedsVersionCheckFn: func(context.Context, domain.Namespace, time.Time) (bool, error) { return true, nil },
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			checks++
			return nil, true
		},
	}
	check := newCheck(r, newTestAsynxArrow(t), nil)

	check.CheckInstalledVersions(context.Background())

	assert.Zero(t, checks)
}

func versionConflict() error {
	return fmt.Errorf("%w: version conflict", asynxModels.ErrPipelineFailed)
}

func rowSequence(
	rows ...domain.Arrow,
) func(context.Context, string) (domain.Arrow, error) {
	var calls atomic.Int32
	return func(context.Context, string) (domain.Arrow, error) {
		i := int(calls.Add(1)) - 1
		if i >= len(rows) {
			i = len(rows) - 1
		}
		return rows[i], nil
	}
}

func TestCheckStale_RowAdvancedMeanwhile_JudgesTheCurrentRow(
	t *testing.T,
) {
	ctx := context.Background()
	axArrow := newTestAsynxArrow(t)
	ns := stableNs()
	seedSelectorRow(t, axArrow, ns, domain.SelectorChannel, domain.Resolved{Ref: "v1.0.0", Commit: "c100"})
	stale, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	_, err = axArrow.SendWait(ctx, arrowcmds.AdvanceArrow{
		Namespace: ns,
		Resolved:  domain.Resolved{Ref: "v1.1.0", Commit: "c110"},
	})
	require.NoError(t, err)

	target := domain.Available{Ref: "v1.1.0", Commit: "c110"}
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(_ context.Context, judged domain.Arrow) (*domain.Available, bool) {
			if judged.Resolved.Commit == target.Commit {
				return nil, true
			}
			return &target, true
		},
	}
	landed := make(chan bool, 1)
	check := newCheck(withInstalled(r, ns), axArrow, sendSyncs(landed))

	check.CheckStale(ctx, stale, time.Time{})

	assert.False(t, <-landed, "the row it was handed is behind, the current one is not")

	got, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.Nil(t, got.Available, "the advanced row is current")
}

func TestCheckInstalledVersions_VersionConflict_RecordsOnRetry(
	t *testing.T,
) {
	var sends atomic.Int32
	var recorded atomic.Pointer[domain.Available]
	ax := &arrowMocks.AsynxArrow{
		GetFn: func(context.Context, string) (domain.Arrow, error) {
			return domain.Arrow{SelectorKind: domain.SelectorChannel, Available: recorded.Load()}, nil
		},
		SendWaitFn: func(_ context.Context, cmd asynxModels.Command[domain.Arrow]) (asynxModels.Event[domain.Arrow], error) {
			if sends.Add(1) == 1 {
				return asynxModels.Event[domain.Arrow]{}, versionConflict()
			}
			rec, ok := cmd.(arrowcmds.RecordAvailable)
			require.True(t, ok)
			recorded.Store(rec.Available)
			return asynxModels.Event[domain.Arrow]{}, nil
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) { return ahead(), true },
	}
	var synced []bool
	check := newCheck(withInstalled(r, stableNs()), ax, func(_ context.Context, _ domain.Namespace, outdated bool) error {
		synced = append(synced, outdated)
		return nil
	})

	check.CheckInstalledVersions(context.Background())

	assert.Equal(t, int32(2), sends.Load())
	assert.Equal(t, ahead(), recorded.Load())
	assert.Equal(t, []bool{true}, synced)
}

func TestCheckInstalledVersions_RetriesExhausted_SyncsFromTheRow(
	t *testing.T,
) {
	var sends atomic.Int32
	ax := &arrowMocks.AsynxArrow{
		GetFn: rowSequence(domain.Arrow{SelectorKind: domain.SelectorChannel}),
		SendWaitFn: func(context.Context, asynxModels.Command[domain.Arrow]) (asynxModels.Event[domain.Arrow], error) {
			sends.Add(1)
			return asynxModels.Event[domain.Arrow]{}, asynxModels.ErrValidation
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) { return ahead(), true },
	}
	var synced []bool
	check := newCheck(withInstalled(r, stableNs()), ax, func(_ context.Context, _ domain.Namespace, outdated bool) error {
		synced = append(synced, outdated)
		return nil
	})

	check.CheckInstalledVersions(context.Background())

	assert.Equal(t, int32(3), sends.Load())
	assert.Equal(t, []bool{false}, synced, "the row holds no Available, so the badge must not say outdated")
}

func TestCheckInstalledVersions_AdvanceLandsWhileJudgingAnUnchangedAnswer_LeavesNoBadge(
	t *testing.T,
) {
	ctx := context.Background()
	axArrow := newTestAsynxArrow(t)
	ns := stableNs()
	installed := domain.Resolved{Ref: "v1.0.0", Commit: "c100"}
	target := domain.Available{Ref: "v1.1.0", Commit: "c110"}
	seedSelectorRow(t, axArrow, ns, domain.SelectorChannel, installed)
	_, err := axArrow.SendWait(ctx, arrowcmds.RecordAvailable{Namespace: ns, Available: &target, JudgedResolved: installed})
	require.NoError(t, err)

	var advanced atomic.Bool
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			if !advanced.Swap(true) {
				_, sendErr := axArrow.SendWait(ctx, arrowcmds.AdvanceArrow{
					Namespace: ns,
					Resolved:  domain.Resolved{Ref: target.Ref, Commit: target.Commit},
				})
				require.NoError(t, sendErr)
			}
			return &target, true
		},
	}
	var synced []bool
	check := newCheck(withInstalled(r, ns), axArrow, func(_ context.Context, _ domain.Namespace, outdated bool) error {
		synced = append(synced, outdated)
		return nil
	})

	check.CheckInstalledVersions(ctx)

	got, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.Nil(t, got.Available)
	assert.NotContains(t, synced, true, "no outdated badge right after the update")
}

func TestCheckInstalledVersions_NoRace_SyncsTheRecordedAnswer(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		answer *domain.Available
		want   []bool
	}{
		{name: "something ahead badges outdated", answer: ahead(), want: []bool{true}},
		{name: "nothing ahead clears the badge", want: []bool{false}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			axArrow := newTestAsynxArrow(t)
			ns := stableNs()
			seedSelectorRow(t, axArrow, ns, domain.SelectorChannel, domain.Resolved{Ref: "v1.0.0", Commit: "c100"})
			r := &arrowStoreMocks.MockCQRS{CheckDriftFn: driftIs(tc.answer)}
			var synced []bool
			check := newCheck(withInstalled(r, ns), axArrow, recordSyncs(&synced))

			check.CheckInstalledVersions(ctx)

			assert.Equal(t, tc.want, synced)
			got, err := axArrow.Get(ctx, ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.answer, got.Available)
		})
	}
}

func recordSyncs(
	synced *[]bool,
) func(context.Context, domain.Namespace, bool) error {
	return func(_ context.Context, _ domain.Namespace, outdated bool) error {
		*synced = append(*synced, outdated)
		return nil
	}
}

func TestCheckInstalledVersions_RowGone_WritesNothing(
	t *testing.T,
) {
	var checked atomic.Bool
	var reads atomic.Int32
	ax := &arrowMocks.AsynxArrow{
		GetFn: func(context.Context, string) (domain.Arrow, error) {
			if reads.Add(1) == 1 {
				return domain.Arrow{Namespace: stableNs()}, nil
			}
			return domain.Arrow{}, asynxModels.ErrNotFound
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			checked.Store(true)
			return ahead(), true
		},
	}
	var synced []bool
	check := newCheck(withInstalled(r, stableNs()), ax, func(_ context.Context, _ domain.Namespace, outdated bool) error {
		synced = append(synced, outdated)
		return nil
	})

	check.CheckInstalledVersions(context.Background())

	assert.False(t, checked.Load(), "a row that is gone is not checked")
	assert.Empty(t, synced)
}

func TestCheckInstalledVersions_AdvanceLandsWhileJudging_RecordsNothingStale(
	t *testing.T,
) {
	ctx := context.Background()
	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	ns := stableNs()
	seedSelectorRow(t, axArrow, ns, domain.SelectorChannel, domain.Resolved{Ref: "v1.0.0", Commit: "c100"})
	require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(ctx, ns))

	target := domain.Available{Ref: "v1.1.0", Commit: "c110"}
	var advanced atomic.Bool
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(_ context.Context, judged domain.Arrow) (*domain.Available, bool) {
			if !advanced.Swap(true) {
				_, sendErr := axArrow.SendWait(ctx, arrowcmds.AdvanceArrow{
					Namespace: ns,
					Resolved:  domain.Resolved{Ref: target.Ref, Commit: target.Commit},
				})
				require.NoError(t, sendErr)
			}
			if judged.Resolved.Commit == target.Commit {
				return nil, true
			}
			return &target, true
		},
	}
	check := newCheck(withInstalled(r, ns), axArrow, runtimeRepo.SetVersionOutdated(axRuntime))

	check.CheckInstalledVersions(ctx)

	got, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.Nil(t, got.Available, "the advanced row is current")
	assert.Equal(t, domain.ArrowStateReady, runtimeState(t, axRuntime, ns), "no outdated badge")
}

func TestCheckInstalledVersions_RowUnreadableAfterWrite_SyncsNothing(
	t *testing.T,
) {
	var reads atomic.Int32
	ax := &arrowMocks.AsynxArrow{
		GetFn: func(context.Context, string) (domain.Arrow, error) {
			if reads.Add(1) > 2 {
				return domain.Arrow{}, errors.New("event store down")
			}
			return domain.Arrow{SelectorKind: domain.SelectorChannel}, nil
		},
	}
	r := &arrowStoreMocks.MockCQRS{
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) { return ahead(), true },
	}
	var synced []bool
	check := newCheck(withInstalled(r, stableNs()), ax, func(_ context.Context, _ domain.Namespace, outdated bool) error {
		synced = append(synced, outdated)
		return nil
	})

	check.CheckInstalledVersions(context.Background())

	assert.Empty(t, synced, "a badge is only ever derived from a row actually read")
}

func TestCheckStale(
	t *testing.T,
) {
	at := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	testCases := []struct {
		name     string
		claimed  bool
		claimErr error
	}{
		{name: "a won claim checks the row", claimed: true},
		{name: "a row checked recently is left alone"},
		{name: "a claim that fails checks nothing", claimed: true, claimErr: errors.New("db down")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			axArrow := newTestAsynxArrow(t)
			arrow := seedCatalogued(t, axArrow, testNs())
			var claimedFrom time.Time
			r := claimAnswering(&claimedFrom, tc.claimed, tc.claimErr)
			landed := make(chan bool, 1)
			check := newCheck(r, axArrow, sendSyncs(landed))

			check.CheckStale(ctx, arrow, at)
			cancel()

			assert.Equal(t, at, claimedFrom)
			requireLanded(t, landed, tc.claimed && tc.claimErr == nil)
		})
	}
}

func claimAnswering(
	claimedFrom *time.Time,
	claimed bool,
	claimErr error,
) *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{
		NeedsVersionCheckFn: func(_ context.Context, _ domain.Namespace, last time.Time) (bool, error) {
			*claimedFrom = last
			return claimed, claimErr
		},
		CheckDriftFn: func(ctx context.Context, _ domain.Arrow) (*domain.Available, bool) {
			return ahead(), ctx.Err() == nil
		},
	}
}

func sendSyncs(
	landed chan<- bool,
) func(context.Context, domain.Namespace, bool) error {
	return func(_ context.Context, _ domain.Namespace, outdated bool) error {
		landed <- outdated
		return nil
	}
}

func requireLanded(
	t *testing.T,
	landed <-chan bool,
	want bool,
) {
	t.Helper()
	if want {
		require.True(t, <-landed, "the check outlives the request that started it")
		return
	}
	require.Empty(t, landed)
}
