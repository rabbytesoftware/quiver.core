package arrow_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	runtimeRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

// ─── Helpers ─────────────────────────────────────────────────────────────────

func newTestAsynxArrow(t *testing.T) asynx.Asynx[domain.Arrow] {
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

// newProjectingTestable builds a catalog with its subscribers registered, so a
// test can drive real events through the single projection that runs the
// callbacks.
func newProjectingTestable(
	t *testing.T,
	r *arrowStoreMocks.MockCQRS,
	axArrow asynx.Asynx[domain.Arrow],
) arrowRepo.Arrow {
	t.Helper()
	cat, err := arrowRepo.NewTestableProjecting(r, axArrow, nil, nil, nil)
	require.NoError(t, err)
	return cat
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

func testArrow() *domain.Arrow {
	return &domain.Arrow{
		Namespace: testNs(),
		ArrowMeta: domain.ArrowMeta{Name: "Test Arrow"},
	}
}

// ─── Tests ───────────────────────────────────────────────────────────────────

func TestList_DelegatesToCQRS(t *testing.T) {
	view := models.ArrowView{
		Namespace: testNs().BareNamespace(),
		Metadata:  *testArrow(),
		Versions:  []models.VersionView{{Namespace: testNs(), State: domain.ArrowStateReady}},
	}
	r := &arrowStoreMocks.MockCQRS{
		ListFn: func(ctx context.Context, userInstalled *bool) ([]models.ArrowView, error) {
			return []models.ArrowView{view}, nil
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)
	result, err := cat.List(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, testNs().BareNamespace(), result[0].Namespace)
}

func TestListRepository_IsTheStores(
	t *testing.T,
) {
	want := []domain.Arrow{*testArrow()}
	r := &arrowStoreMocks.MockCQRS{
		ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) { return want, nil },
	}

	got, err := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil).ListRepository(context.Background(), testNs())

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestList_Error(t *testing.T) {
	r := &arrowStoreMocks.MockCQRS{
		ListFn: func(ctx context.Context, userInstalled *bool) ([]models.ArrowView, error) {
			return nil, errors.New("db error")
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)
	_, err := cat.List(context.Background(), nil)
	require.Error(t, err)
}

func TestGet_DelegatesToCQRS(t *testing.T) {
	expected := testArrow()
	r := &arrowStoreMocks.MockCQRS{
		GetFn: func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return expected, nil
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)
	got, err := cat.Get(context.Background(), testNs())
	require.NoError(t, err)
	assert.Equal(t, expected, got)
}

func TestExists_UsesAsynxArrow(t *testing.T) {
	axArrow := newTestAsynxArrow(t)
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)

	// Arrow does not exist yet
	exists, err := cat.Exists(context.Background(), testNs())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestGetDetail_DelegatesToCQRS(t *testing.T) {
	expected := &models.ArrowDetailView{
		Metadata: *testArrow(),
		State:    domain.ArrowStateReady,
	}
	r := &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(ctx context.Context, ns domain.Namespace) (*models.ArrowDetailView, error) {
			return expected, nil
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)
	got, err := cat.GetDetail(context.Background(), testNs())
	require.NoError(t, err)
	assert.Equal(t, expected, got)
}

// ─── GetDetail: version-check trigger ────────────────────────────────────────

func TestGetDetail_NilView_SkipsVersionCheck(t *testing.T) {
	var needsCalled atomic.Bool
	r := &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
			return nil, nil
		},
		NeedsVersionCheckFn: func(context.Context, domain.Namespace, time.Time) (bool, error) {
			needsCalled.Store(true)
			return false, nil
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)

	view, err := cat.GetDetail(context.Background(), testNs())
	require.NoError(t, err)
	assert.Nil(t, view)
	assert.False(t, needsCalled.Load())
}

func TestGetDetail_StoreError_PropagatesAndSkipsCheck(t *testing.T) {
	wantErr := errors.New("boom")
	r := &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
			return nil, wantErr
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)

	_, err := cat.GetDetail(context.Background(), testNs())
	assert.ErrorIs(t, err, wantErr)
}

func TestGetDetail_DoesNotNeedCheck_NeverCallsDrift(t *testing.T) {
	ns := testNs()
	var driftCalled atomic.Bool
	r := &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
			return &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: ns}}, nil
		},
		NeedsVersionCheckFn: func(context.Context, domain.Namespace, time.Time) (bool, error) {
			return false, nil
		},
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			driftCalled.Store(true)
			return &domain.Available{Ref: "v2.0.0", Commit: "c2"}, true
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)

	_, err := cat.GetDetail(context.Background(), ns)
	require.NoError(t, err)
	assert.False(t, driftCalled.Load())
}

// NeedsVersionCheck erroring must not fail the read GetDetail exists to
// serve — the version signal is best-effort, the detail view is not.
func TestGetDetail_NeedsVersionCheckErrors_StillReturnsView(t *testing.T) {
	ns := testNs()
	var driftCalled atomic.Bool
	r := &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
			return &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: ns}}, nil
		},
		NeedsVersionCheckFn: func(context.Context, domain.Namespace, time.Time) (bool, error) {
			return false, errors.New("db down")
		},
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			driftCalled.Store(true)
			return &domain.Available{Ref: "v2.0.0", Commit: "c2"}, true
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)

	view, err := cat.GetDetail(context.Background(), ns)
	require.NoError(t, err)
	require.NotNil(t, view)
	assert.False(t, driftCalled.Load())
}

// The end-to-end path: GetDetail launches the check in the background (the
// call itself returns immediately) and the check's outcome lands on the
// aggregate once the goroutine runs. This is the test that would catch the
// whole feature being silently inert at the trigger layer, the mirror of
// TestProjectVersionChecked_WritesReadModelAndAnnounces at the projection
// layer.
func TestGetDetail_NeedsCheck_LaunchesBackgroundCheckThatLands(t *testing.T) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)
	arrow, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)

	r := &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
			return &models.ArrowDetailView{Metadata: arrow}, nil
		},
		NeedsVersionCheckFn: func(context.Context, domain.Namespace, time.Time) (bool, error) {
			return true, nil
		},
		CheckDriftFn: func(context.Context, domain.Arrow) (*domain.Available, bool) {
			return &domain.Available{Ref: "v2.0.0", Commit: "c2"}, true
		},
	}
	cat := arrowRepo.NewTestable(r, axArrow, nil, nil)

	_, err = cat.GetDetail(context.Background(), ns)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		got, getErr := axArrow.Get(context.Background(), ns.String())
		return getErr == nil && got.Available != nil && got.Available.Ref == "v2.0.0"
	}, 2*time.Second, 10*time.Millisecond, "background version check never landed on the aggregate")
}

func TestGetManifest_DelegatesToCQRS(t *testing.T) {
	expected := testArrow()
	r := &arrowStoreMocks.MockCQRS{
		GetManifestFn: func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return expected, nil
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)
	got, err := cat.GetManifest(context.Background(), testNs())
	require.NoError(t, err)
	assert.Equal(t, expected, got)
}

func TestResolveManifest_DelegatesToCQRS(t *testing.T) {
	expected := testArrow()
	r := &arrowStoreMocks.MockCQRS{
		ResolveManifestFn: func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return expected, nil
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)
	got, err := cat.ResolveManifest(context.Background(), testNs())
	require.NoError(t, err)
	assert.Equal(t, expected, got)
}

func TestMarkInstalled_SendsCommand(t *testing.T) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	// Seed an arrow first so MarkInstalled can find it
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err = cat.MarkInstalled(context.Background(), ns, time.Now().UTC())
	require.NoError(t, err)

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, got.InstalledAt.IsZero())
	assert.Equal(t, "v1.0.0", got.Namespace.Ref())
}

// A namespace that resolved to a default branch is installed at that branch: the
// branch is the ref, so the stamp lands on the branch's own aggregate.
func TestMarkInstalled_DefaultBranchRef_StampsTheBranchRow(t *testing.T) {
	axArrow := newTestAsynxArrow(t)
	ns := domain.Namespace("github.com/user/repo@master")

	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err = cat.MarkInstalled(context.Background(), ns, time.Now().UTC())
	require.NoError(t, err)

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, got.InstalledAt.IsZero())
	assert.Equal(t, "master", got.Namespace.Ref())
}

func TestMarkUninstalled_ClearsTheInstalledStamp(t *testing.T) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	require.NoError(t, cat.MarkInstalled(context.Background(), ns, time.Now().UTC()))
	require.NoError(t, cat.MarkUninstalled(context.Background(), ns))

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.True(t, got.InstalledAt.IsZero())
}

// Nothing installs an arrow that is not in the catalog, so a stamp asked for on
// an unknown namespace is a state violation rather than a silent no-op.
func TestMarkUninstalled_UnknownNamespace_Errors(t *testing.T) {
	axArrow := newTestAsynxArrow(t)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err := cat.MarkUninstalled(context.Background(), testNs())

	require.Error(t, err)
}

func TestMarkLastUsed_SendsCommand(t *testing.T) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	// Seed an arrow first so MarkLastUsed can find it
	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err = cat.MarkLastUsed(context.Background(), ns, time.Now().UTC())
	require.NoError(t, err)

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, got.LastUsedAt.IsZero())
	assert.Equal(t, "v1.0.0", got.Namespace.Ref())
}

// Nothing runs an arrow that is not in the catalog, so a stamp asked for on
// an unknown namespace is a state violation rather than a silent no-op.
func TestMarkLastUsed_UnknownNamespace_Errors(t *testing.T) {
	axArrow := newTestAsynxArrow(t)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err := cat.MarkLastUsed(context.Background(), testNs(), time.Now().UTC())

	require.Error(t, err)
}

func TestForget_UsesAsynxArrow(t *testing.T) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err = cat.Forget(context.Background(), ns)
	require.NoError(t, err)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestValidateManifest_Valid(t *testing.T) {
	arrow := testArrow()
	arrow.Targets = map[domain.OS]domain.Target{domain.OSDarwinARM64: {}}
	m := &mocks.Manifold{ParseArrowResult: arrow}
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), nil, m)
	result, err := cat.ValidateManifest(context.Background(), []byte("data"))
	require.NoError(t, err)
	assert.True(t, result.Valid)
}

func TestAdd_StampsIdentityAndSelectorState(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	requested := testNs().BareNamespace()
	identity := requested.WithRef("stable")
	resolved := &domain.Arrow{
		Namespace:    identity,
		ArrowMeta:    domain.ArrowMeta{Name: "Test Arrow"},
		SelectorKind: domain.SelectorChannel,
		Resolved:     domain.Resolved{Ref: "v1.2.0", Commit: "c12", Fingerprint: "c12"},
	}

	projected := make(chan domain.Arrow, 1)
	r := &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return identity, resolved, nil
		},
		ProjectFn: func(_ context.Context, arrow domain.Arrow) error {
			projected <- arrow
			return nil
		},
	}
	cat := newProjectingTestable(t, r, axArrow)
	require.NoError(t, cat.Add(context.Background(), requested))

	got, err := axArrow.Get(context.Background(), identity.String())
	require.NoError(t, err)
	assert.Equal(t, domain.SelectorChannel, got.SelectorKind)
	assert.Equal(t, resolved.Resolved, got.Resolved)
	assert.True(t, got.UserInstalled)

	exists, err := axArrow.Exists(context.Background(), requested.String())
	require.NoError(t, err)
	assert.False(t, exists, "nothing may be keyed by the requested refless namespace")

	select {
	case arrow := <-projected:
		assert.Equal(t, identity, arrow.Namespace)
		assert.Equal(t, domain.SelectorChannel, arrow.SelectorKind)
		assert.Equal(t, resolved.Resolved, arrow.Resolved)
	default:
		t.Fatal("the added row never reached the read model")
	}
}

func TestShutdown_DelegatesToAsynxArrow(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err := cat.Shutdown(context.Background())
	require.NoError(t, err)
}

type addArrowCommand struct {
	ns            domain.Namespace
	userInstalled bool
}

func (c addArrowCommand) AggregateID() string  { return c.ns.String() }
func (c addArrowCommand) EventName() string    { return "arrow.added." + c.ns.String() }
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

func addArrowCmdUserInstalled(ns domain.Namespace) asynxModels.Command[domain.Arrow] {
	return addArrowCommand{ns: ns, userInstalled: true}
}

// ─── arrowRepo.New coverage ─────────────────────────────────────────────────────

func TestNew_Success(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	cat, err := arrowRepo.New(db, axArrow, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, cat)
}

func TestNew_CQRSError(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	_, err = arrowRepo.New(db, axArrow, nil, nil, nil)
	require.Error(t, err)
}

func TestNew_ShutdownBeforeInit_ReturnsError(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)

	_ = axArrow.Shutdown(context.Background())
	_, err = arrowRepo.New(db, axArrow, nil, nil, nil)
	require.Error(t, err)
}

func TestNew_WithVault_OnForgetRegistered(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	v := &mocks.Vault{}
	cat, err := arrowRepo.New(db, axArrow, v, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, cat)
}

// ─── New: forget projection error ─────────────────────────────────────────────

func TestNew_ForgetProjectionError(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := &arrowMocks.AsynxArrow{
		OnForgetFn: func(_ asynxModels.ForgetHandler[domain.Arrow]) (string, error) {
			return "", errors.New("on-forget error")
		},
	}

	v := &mocks.Vault{}
	_, err = arrowRepo.New(db, axArrow, v, nil, nil)
	require.Error(t, err)
}

func TestNew_TopicSubscribeError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := &arrowMocks.AsynxArrow{
		SubscribeFn: func(
			_ string,
			_ asynxModels.ProjectionHandler[domain.Arrow],
			_ ...asynxModels.SubscriptionOpt[domain.Arrow],
		) (string, error) {
			return "", errors.New("subscribe error")
		},
	}

	_, err = arrowRepo.New(db, axArrow, nil, nil, nil)
	require.Error(t, err)
}

func TestOnArrowAdded_CallbackFiresOnAdd(
	t *testing.T,
) {
	ns := testNs()
	arrow := testArrow()
	callbackFired := false
	var capturedNs domain.Namespace
	var capturedArrow domain.Arrow

	axArrow := newTestAsynxArrow(t)
	cat := newProjectingTestable(t, &arrowStoreMocks.MockCQRS{
		GetFn: func(ctx context.Context, id domain.Namespace) (*domain.Arrow, error) {
			return arrow, nil
		},
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, arrow, nil
		},
	}, axArrow)

	err := cat.OnArrowAdded(func(ctx context.Context, captureNs domain.Namespace, captureArrow domain.Arrow) error {
		callbackFired = true
		capturedNs = captureNs
		capturedArrow = captureArrow
		return nil
	})
	require.NoError(t, err)

	err = cat.Add(context.Background(), ns)
	require.NoError(t, err)
	axArrow.WaitPublish()

	require.True(t, callbackFired, "callback should have fired")
	assert.Equal(t, ns, capturedNs)
	assert.Equal(t, ns, capturedArrow.Namespace)
}

func TestOnArrowRemoved_CallbackFiresOnRemove(
	t *testing.T,
) {
	ns := testNs()
	callbackFired := false
	var capturedNs domain.Namespace

	axArrow := newTestAsynxArrow(t)
	cat := newProjectingTestable(t, &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(ctx context.Context, reqNs domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, testArrow(), nil
		},
	}, axArrow)

	err := cat.OnArrowRemoved(func(ctx context.Context, captureNs domain.Namespace) error {
		callbackFired = true
		capturedNs = captureNs
		return nil
	})
	require.NoError(t, err)

	err = cat.Add(context.Background(), ns)
	require.NoError(t, err)
	axArrow.WaitPublish()

	err = cat.Remove(context.Background(), ns)
	require.NoError(t, err)
	axArrow.WaitPublish()

	require.True(t, callbackFired, "callback should have fired")
	assert.Equal(t, ns, capturedNs)
}

func TestSearch_DelegatesToCQRS(
	t *testing.T,
) {
	hit := models.CatalogHit{
		Namespace:  testNs().BareNamespace(),
		Metadata:   *testArrow(),
		Refs:       []string{"v1.0.0"},
		Provenance: models.ProvenanceInstalled,
	}
	var seen models.SearchQuery
	r := &arrowStoreMocks.MockCQRS{
		SearchFn: func(ctx context.Context, q models.SearchQuery) ([]models.CatalogHit, error) {
			seen = q
			return []models.CatalogHit{hit}, nil
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)

	q := models.SearchQuery{Text: "test", OS: domain.OSLinuxAMD64, Limit: 7}
	got, err := cat.Search(context.Background(), q)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, hit, got[0])
	assert.Equal(t, q, seen)
}

func TestSearch_Error(
	t *testing.T,
) {
	r := &arrowStoreMocks.MockCQRS{
		SearchFn: func(ctx context.Context, q models.SearchQuery) ([]models.CatalogHit, error) {
			return nil, errors.New("db error")
		},
	}
	cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), nil, nil)
	_, err := cat.Search(context.Background(), models.SearchQuery{Text: "test"})
	require.Error(t, err)
}

type recordingHub struct {
	mu     sync.Mutex
	events []apphub.ArrowEvent
}

func (h *recordingHub) BroadcastArrow(
	e apphub.ArrowEvent,
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, e)
}

func (h *recordingHub) BroadcastArrowRuntime(
	_ domainRuntime.ArrowRuntime,
) {
}

func (h *recordingHub) BroadcastCollection(
	_ apphub.CollectionEvent,
) {
}

func (h *recordingHub) BroadcastDownloads(
	apphub.DownloadEvent,
) {
}

func (h *recordingHub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.events)
}

func (h *recordingHub) kinds() []apphub.CatalogEventKind {
	h.mu.Lock()
	defer h.mu.Unlock()
	kinds := make([]apphub.CatalogEventKind, 0, len(h.events))
	for _, e := range h.events {
		kinds = append(kinds, e.Kind)
	}
	return kinds
}

// ─── Add-time preinstalled detection ─────────────────────────────────────────

func newTestAsynxRuntime(t *testing.T) asynx.Asynx[domainRuntime.ArrowRuntime] {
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

// preinstalledArrow is a manifest that opts into Add-time detection for the
// running platform, which is the only target Add ever looks at.
func preinstalledArrow(ns domain.Namespace) *domain.Arrow {
	return &domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "Preinstalled Arrow"},
		Targets: map[domain.OS]domain.Target{
			domain.CurrentOS(): {
				Lifecycle: domain.TargetLifecycle{
					Preinstalled: domainStep.StepList{
						domainStep.NewRunStep("Detect", "true", false, "10s", true),
					},
				},
			},
		},
	}
}

func resolvesTo(ns domain.Namespace, arrow *domain.Arrow) *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{
		ResolveInstallFn: func(_ context.Context, _ domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
			return ns, arrow, nil
		},
	}
}

// detects is a probe that reports the arrow as already present.
func detects() arrowRepo.PreinstalledProbeFn {
	return func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
		return nil
	}
}

// TestArrowService_Add_PreinstalledDetected_MarksReadyDirectly is the contract
// this whole mechanism exists for: an arrow whose preinstalled block detects an
// existing install lands in the catalog as UserInstalled with its runtime
// already Ready — never installed, never Absent.
func TestArrowService_Add_PreinstalledDetected_MarksReadyDirectly(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	axRuntime := newTestAsynxRuntime(t)

	cat := arrowRepo.NewTestable(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(), detects(), runtimeRepo.MarkPreinstalled(axRuntime),
			runtimeRepo.ForgetPreinstalled(axRuntime),
		),
	)

	require.NoError(t, cat.Add(ctx, ns))

	arrow, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.True(t, arrow.UserInstalled)

	rt, err := axRuntime.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, rt.State)
	assert.Equal(t, ns, rt.Ref)
	assert.Nil(t, rt.Execution, "a detected arrow was never executed")
}

// TestArrowService_Add_PreinstalledDetected_NoAbsentWindow proves the ordering
// rather than arguing it. The OnArrowAdded callback runs inside the
// arrow.added projection, before the read model is written and before Add
// returns — the earliest instant anything in this process can observe the
// arrow at all. The runtime must already read Ready there, so there is no
// interleaving in which a caller sees UserInstalled with an Absent runtime.
func TestArrowService_Add_PreinstalledDetected_NoAbsentWindow(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	axRuntime := newTestAsynxRuntime(t)

	cat, err := arrowRepo.NewTestableProjecting(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(), detects(), runtimeRepo.MarkPreinstalled(axRuntime),
			runtimeRepo.ForgetPreinstalled(axRuntime),
		),
	)
	require.NoError(t, err)

	var (
		mu       sync.Mutex
		observed []domain.ArrowState
	)
	require.NoError(t, cat.OnArrowAdded(func(cbCtx context.Context, cbNs domain.Namespace, _ domain.Arrow) error {
		rt, getErr := axRuntime.Get(cbCtx, cbNs.String())
		mu.Lock()
		defer mu.Unlock()
		if errors.Is(getErr, asynxModels.ErrNotFound) {
			observed = append(observed, domain.ArrowStateAbsent)
			return nil
		}
		if getErr != nil {
			return getErr
		}
		observed = append(observed, rt.State)
		return nil
	}))

	require.NoError(t, cat.Add(ctx, ns))

	// No WaitPublish: addArrowCommand sends with SendWait, which asynx
	// documents as blocking until every subscribed projection has finished, so
	// the callback has necessarily already run by the time Add returns. Reading
	// without waiting is the point — it also pins down that a caller who reads
	// the instant Add returns cannot get ahead of the projection either.
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []domain.ArrowState{domain.ArrowStateReady}, observed,
		"the runtime must already be Ready the first instant the arrow is observable")
}

// TestArrowService_Add_NoPreinstalledBlock_UnchangedBehavior is the regression
// guard for every ordinary arrow in the system: with no preinstalled block
// declared, Add must not probe, must not touch the runtime aggregate, and must
// leave exactly what it left before — a UserInstalled catalog row with no
// ArrowRuntime at all (runtime.GetState maps that not-found to Absent).
func TestArrowService_Add_NoPreinstalledBlock_UnchangedBehavior(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	axRuntime := newTestAsynxRuntime(t)

	var probed, marked, forgotten atomic.Bool
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, testArrow()), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				probed.Store(true)
				return nil
			},
			func(cbCtx context.Context, cbNs domain.Namespace) error {
				marked.Store(true)
				return runtimeRepo.MarkPreinstalled(axRuntime)(cbCtx, cbNs)
			},
			func(_ context.Context, _ domain.Namespace) error {
				forgotten.Store(true)
				return nil
			},
		),
	)

	require.NoError(t, cat.Add(ctx, ns))

	assert.False(t, probed.Load(), "an arrow with no preinstalled block must never be probed")
	assert.False(t, marked.Load(), "an arrow with no preinstalled block must never touch the runtime")
	assert.False(t, forgotten.Load(), "an arrow with no preinstalled block must never touch the runtime")

	arrow, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.True(t, arrow.UserInstalled)

	exists, err := axRuntime.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, exists, "today's behaviour: a freshly added arrow has no runtime aggregate yet")
}

// TestArrowService_Add_PreinstalledNotDetected_UnchangedBehavior covers the
// other half of "unchanged": the block is declared, the probe runs, and it
// finds nothing. The arrow must land exactly as an ordinary one does.
func TestArrowService_Add_PreinstalledNotDetected_UnchangedBehavior(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	axRuntime := newTestAsynxRuntime(t)

	var marked, forgotten atomic.Bool
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				return errors.New("exit status 1")
			},
			func(_ context.Context, _ domain.Namespace) error {
				marked.Store(true)
				return nil
			},
			func(cbCtx context.Context, cbNs domain.Namespace) error {
				forgotten.Store(true)
				return runtimeRepo.ForgetPreinstalled(axRuntime)(cbCtx, cbNs)
			},
		),
	)

	require.NoError(t, cat.Add(ctx, ns))

	assert.False(t, marked.Load(), "a probe that finds nothing must not mark the runtime")
	assert.True(t, forgotten.Load(), "a negative probe must always clear any stale runtime before returning")

	arrow, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.True(t, arrow.UserInstalled)

	exists, err := axRuntime.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

// TestArrowService_Add_PreinstalledNotDetected_ClearsOrphanRuntime reproduces
// the exact sequence a prior review found: an earlier Add detected the arrow
// and marked its runtime Ready, then died before its own catalog row was ever
// written (a crash, a store error) — the software is then removed from the
// machine, and a later Add for the same namespace probes again and finds
// nothing. Without markIfPreinstalled clearing the orphan on that negative
// probe, this Add would silently inherit the earlier attempt's stale Ready:
// an arrow reported installed with no verified detection behind it, which is
// exactly what this mechanism exists to prevent.
func TestArrowService_Add_PreinstalledNotDetected_ClearsOrphanRuntime(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	axRuntime := newTestAsynxRuntime(t)

	// Simulate step 1: an earlier Add's probe detected the arrow and marked
	// the runtime Ready directly — the same call markIfPreinstalled itself
	// would have made — without ever going through Add, so no catalog row
	// exists for it. This is the orphan the earlier attempt's crash left
	// behind.
	require.NoError(t, runtimeRepo.MarkPreinstalled(axRuntime)(ctx, ns))
	orphan, err := axRuntime.Get(ctx, ns.String())
	require.NoError(t, err)
	require.Equal(t, domain.ArrowStateReady, orphan.State, "the orphan must actually be Ready before this test proves anything")

	exists, err := axArrow.Exists(ctx, ns.String())
	require.NoError(t, err)
	require.False(t, exists, "the orphan's own Add never reached the catalog write")

	// Step 3: a later Add for the same namespace, whose own probe finds
	// nothing this time (the software was removed from the machine).
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				return errors.New("exit status 1")
			},
			runtimeRepo.MarkPreinstalled(axRuntime),
			runtimeRepo.ForgetPreinstalled(axRuntime),
		),
	)

	require.NoError(t, cat.Add(ctx, ns))

	// Step 4: the catalog row now exists (this Add's own doing), and the
	// orphan Ready runtime from the first, incomplete attempt must be gone —
	// not silently inherited.
	arrow, err := axArrow.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.True(t, arrow.UserInstalled)

	stillExists, err := axRuntime.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, stillExists, "a negative probe must clear the orphan Ready runtime a prior incomplete Add left behind")
}

// TestArrowService_Add_PreinstalledForgetFails_AddsNothing: a negative probe
// that cannot clear a potential orphan runtime must fail the add rather than
// silently proceed on an answer it could not verify — the exact same
// all-or-nothing discipline TestArrowService_Add_PreinstalledMarkFails_AddsNothing
// already enforces for the positive-detection path.
func TestArrowService_Add_PreinstalledForgetFails_AddsNothing(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })

	forgetErr := errors.New("runtime store is down")
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				return errors.New("exit status 1")
			},
			func(_ context.Context, _ domain.Namespace) error { return nil },
			func(_ context.Context, _ domain.Namespace) error { return forgetErr },
		),
	)

	err := cat.Add(ctx, ns)

	require.Error(t, err)
	assert.ErrorIs(t, err, forgetErr)

	exists, err := axArrow.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, exists, "no catalog row may exist when a possible orphan runtime could not be cleared")
}

// TestArrowService_Add_PreinstalledMarkFails_AddsNothing keeps the two
// aggregates all-or-nothing. A runtime that cannot be marked Ready would leave
// the catalog row readable at Absent — the one state this mechanism exists to
// prevent — so the add fails instead and no row is written.
func TestArrowService_Add_PreinstalledMarkFails_AddsNothing(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })

	cat := arrowRepo.NewTestable(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(), detects(),
			func(_ context.Context, _ domain.Namespace) error {
				return errors.New("runtime store is down")
			},
			func(_ context.Context, _ domain.Namespace) error { return nil },
		),
	)

	require.Error(t, cat.Add(ctx, ns))

	exists, err := axArrow.Exists(ctx, ns.String())
	require.NoError(t, err)
	assert.False(t, exists, "no catalog row may exist when its runtime could not be marked Ready")
}

// TestArrowService_Add_PreinstalledAlreadyCatalogued_SkipsProbe keeps repeated
// Add calls cheap and non-destructive: quiver.desktop announces itself on every
// boot, and re-probing would spawn a subprocess each time and could stomp a
// runtime that has since moved on from Ready.
func TestArrowService_Add_PreinstalledAlreadyCatalogued_SkipsProbe(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })

	_, err := axArrow.Send(ctx, addArrowCmdUserInstalled(ns))
	require.NoError(t, err)

	var probed atomic.Bool
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				probed.Store(true)
				return nil
			},
			func(_ context.Context, _ domain.Namespace) error { return nil },
			func(_ context.Context, _ domain.Namespace) error { return nil },
		),
	)

	require.NoError(t, cat.Add(ctx, ns))
	assert.False(t, probed.Load(), "an arrow already in the catalog must not be re-probed")
}

// TestArrowService_Add_PreinstalledForeignPlatform_SkipsProbe: a preinstalled
// block declared only for another platform is not this machine's business.
func TestArrowService_Add_PreinstalledForeignPlatform_SkipsProbe(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })

	foreign := domain.OSLinuxAMD64
	if domain.CurrentOS() == foreign {
		foreign = domain.OSWindowsAMD64
	}
	arrow := preinstalledArrow(ns)
	arrow.Targets = map[domain.OS]domain.Target{foreign: arrow.Targets[domain.CurrentOS()]}

	var probed atomic.Bool
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, arrow), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				probed.Store(true)
				return nil
			},
			func(_ context.Context, _ domain.Namespace) error { return nil },
			func(_ context.Context, _ domain.Namespace) error { return nil },
		),
	)

	require.NoError(t, cat.Add(ctx, ns))
	assert.False(t, probed.Load())
}

func TestArrowService_Add_Extension_RunsNothingAndIsNotReady(
	t *testing.T,
) {
	probed := preinstalledArrow(testNs())
	startable := &domain.Arrow{Namespace: testNs(), Targets: map[domain.OS]domain.Target{domain.CurrentOS(): {
		Lifecycle: domain.TargetLifecycle{Execute: domainStep.StepList{domainStep.NewRunStep("", "serve", false, "", true)}},
	}}}
	touched := func(context.Context, domain.Namespace) error {
		t.Error("the runtime of an extension was touched")
		return nil
	}
	probe := func(ctx context.Context, ns domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
		return touched(ctx, ns)
	}
	detection := arrowRepo.WithPreinstalledDetection(domain.CurrentOS(), probe, touched, touched)
	for name, arrow := range map[string]*domain.Arrow{"with a probe": probed, "without an install": startable} {
		t.Run(name, func(t *testing.T) {
			arrow.Extends = &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}
			cat := arrowRepo.NewTestable(resolvesTo(testNs(), arrow), newTestAsynxArrow(t), nil, nil, detection)

			require.NoError(t, cat.Add(t.Context(), testNs()))
		})
	}
}

// TestArrowService_Add_PreinstalledProbeVariables checks the probe is expanded
// against the facts Add can compute without an aggregate, a workdir or a port
// allocation — none of which exist for a namespace that is not in the catalog
// yet.
func TestArrowService_Add_PreinstalledProbeVariables(t *testing.T) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	axRuntime := newTestAsynxRuntime(t)

	arrow := preinstalledArrow(ns)
	arrow.Variables = []domain.Variable{
		{Name: "WITH_DEFAULT", Default: "yes"},
		{Name: "WITHOUT_DEFAULT"},
	}

	var (
		mu   sync.Mutex
		vars map[string]string
	)
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, arrow), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, got map[string]string) error {
				mu.Lock()
				defer mu.Unlock()
				vars = got
				return nil
			},
			runtimeRepo.MarkPreinstalled(axRuntime),
			runtimeRepo.ForgetPreinstalled(axRuntime),
		),
	)

	require.NoError(t, cat.Add(ctx, ns))

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, ns.String(), vars[domain.VarArrowNamespace])
	assert.Equal(t, domain.CurrentOS().String(), vars[domain.VarPlatform])
	assert.Equal(t, ns.Ref(), vars[domain.VarRef])
	assert.Equal(t, "yes", vars["WITH_DEFAULT"])
	assert.NotContains(t, vars, "WITHOUT_DEFAULT", "a variable with no default has no value to expand to")
	assert.NotContains(t, vars, domain.VarWorkdir, "no workdir exists for an arrow that is not in the catalog yet")
	assert.NotContains(t, vars, domain.VarInstallPath)
}

// TestArrowService_Add_PreinstalledCatalogLookupFails_AddsNothing: Add cannot
// tell a first announcement from a repeat one without this read, and probing on
// a wrong answer would re-run the check against a runtime that has moved on. It
// fails the add rather than guessing.
func TestArrowService_Add_PreinstalledCatalogLookupFails_AddsNothing(t *testing.T) {
	ctx := context.Background()
	ns := testNs()

	lookupErr := errors.New("event store unavailable")
	var probed atomic.Bool
	axArrow := &arrowMocks.AsynxArrow{
		ExistsFn: func(context.Context, string) (bool, error) { return false, lookupErr },
	}

	cat := arrowRepo.NewTestable(
		resolvesTo(ns, preinstalledArrow(ns)), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				probed.Store(true)
				return nil
			},
			func(_ context.Context, _ domain.Namespace) error { return nil },
			func(_ context.Context, _ domain.Namespace) error { return nil },
		),
	)

	err := cat.Add(ctx, ns)

	require.ErrorIs(t, err, lookupErr)
	assert.False(t, probed.Load(), "nothing is probed on an answer Add could not get")
}

// ─── Advance / Adopt ─────────────────────────────────────────────────────────

func rollingNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@nightly-latest")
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

// failOnNetworkManifold answers ParseArrow and fails the test on any remote
// fetch, so a test proves a method never touched the network.
func failOnNetworkManifold(t *testing.T, parsed *domain.Arrow) *mocks.Manifold {
	t.Helper()
	return &mocks.Manifold{
		ParseArrowResult: parsed,
		ResolveArrowFunc: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, []byte, string, error) {
			t.Errorf("ResolveArrow(%s) must never be called", ns)
			return nil, nil, "", errors.New("network")
		},
		ResolveArrowAtCommitFn: func(_ context.Context, ns domain.Namespace, _, _ string) (*domain.Arrow, []byte, string, error) {
			t.Errorf("ResolveArrowAtCommit(%s) must never be called", ns)
			return nil, nil, "", errors.New("network")
		},
	}
}

func TestAdvance_MovesTheSameRowToTheTarget(
	t *testing.T,
) {
	ns := rollingNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	var projected []domain.Arrow
	var mu sync.Mutex
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, a domain.Arrow) error {
			mu.Lock()
			defer mu.Unlock()
			projected = append(projected, a)
			return nil
		},
	}
	v := &mocks.Vault{}
	var fetchedRef, fetchedCommit string
	m := &mocks.Manifold{
		ResolveArrowAtCommitFn: func(_ context.Context, got domain.Namespace, ref, commit string) (*domain.Arrow, []byte, string, error) {
			assert.Equal(t, ns, got)
			fetchedRef, fetchedCommit = ref, commit
			return &domain.Arrow{Namespace: got, ArrowMeta: domain.ArrowMeta{Name: "New"}}, []byte("raw"), "ARROW.md", nil
		},
	}
	hub := &recordingHub{}
	cat, err := arrowRepo.NewTestableProjecting(r, axArrow, v, m, hub)
	require.NoError(t, err)

	var updated, removed atomic.Int32
	require.NoError(t, cat.OnArrowUpdated(func(_ context.Context, _ domain.Namespace, _ *domain.Arrow) error {
		updated.Add(1)
		return nil
	}))
	require.NoError(t, cat.OnArrowRemoved(func(_ context.Context, _ domain.Namespace) error {
		removed.Add(1)
		return nil
	}))

	installed := domain.Resolved{Ref: "nightly-latest", Commit: "old111", Fingerprint: "old111"}
	seedSelectorRow(t, axArrow, ns, domain.SelectorPin, installed)
	_, err = axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{
		Namespace:      ns,
		Available:      &domain.Available{Ref: "nightly-latest", Commit: "new222"},
		JudgedResolved: installed,
	})
	require.NoError(t, err)

	require.NoError(t, cat.Advance(context.Background(), ns, domain.Available{Ref: "nightly-latest", Commit: "new222"}, nil))

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, ns, got.Namespace)
	assert.Equal(t, domain.Resolved{Ref: "nightly-latest", Commit: "new222", Fingerprint: "new222"}, got.Resolved)
	assert.Nil(t, got.Available)
	assert.Equal(t, "New", got.Name)
	assert.True(t, got.UserInstalled)
	assert.Equal(t, "new222", fetchedCommit)
	assert.Equal(t, "nightly-latest", fetchedRef)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Zero(t, removed.Load(), "an advance must never forget the row")
	assert.Equal(t, int32(1), updated.Load(), "an advance must re-sync the dependency graph")

	assert.Equal(t, []string{"delete " + ns.String(), "put " + ns.String()}, v.ArrowOps)
	require.NotEmpty(t, v.PutArrowFiles)
	assert.NotNil(t, v.PutArrowFiles[len(v.PutArrowFiles)-1].Meta)

	mu.Lock()
	last := projected[len(projected)-1]
	mu.Unlock()
	assert.Equal(t, "new222", last.Resolved.Commit, "the read model must carry the advanced row")
	assert.Nil(t, last.Available)
	assert.Equal(t, apphub.CatalogUpserted, hub.kinds()[len(hub.kinds())-1])
}

// adoptedManifest is a parsed manifest with every field RefreshManifest
// carries set, so a comparison that skipped one would show.
func adoptedManifest(name string) *domain.Arrow {
	return &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Name: name, Description: name + " description"},
		Variables: []domain.Variable{{Name: name + "_VAR", Default: "1"}},
		Targets:   map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}},
		Readme:    name + " readme",
	}
}

// Seeding the same identity again with different bytes must land the new
// manifest on the row, not only in the cache, and touch nothing else.
func TestAdopt_UnchangedResolved_NewManifest_RefreshesTheRow(t *testing.T) {
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	m := failOnNetworkManifold(t, adoptedManifest("First"))
	v := &mocks.Vault{}
	cat, err := arrowRepo.New(db, axArrow, v, m, nil)
	require.NoError(t, err)
	resolved := domain.Resolved{Ref: "v1.0.0"}
	require.NoError(t, cat.Adopt(context.Background(), ns, domain.SelectorPin, resolved, []byte("first"), "ARROW.md"))
	installedAt := time.Now().UTC().Truncate(time.Second)
	_, err = axArrow.SendWait(context.Background(), arrowcmds.MarkInstalled{Namespace: ns, InstalledAt: installedAt})
	require.NoError(t, err)
	available := &domain.Available{Ref: "v1.1.0", Commit: "c11"}
	_, err = axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{Namespace: ns, Available: available, JudgedResolved: resolved})
	require.NoError(t, err)

	m.ParseArrowResult = adoptedManifest("Second")
	require.NoError(t, cat.Adopt(context.Background(), ns, domain.SelectorPin, resolved, []byte("second"), "ARROW.md"))

	got, err := axArrow.Get(context.Background(), ns.String())
	require.NoError(t, err)
	want := adoptedManifest("Second")
	assert.Equal(t, want.ArrowMeta, got.ArrowMeta)
	assert.Equal(t, want.Variables, got.Variables)
	assert.Equal(t, want.Targets, got.Targets)
	assert.Equal(t, want.Readme, got.Readme)
	assert.Equal(t, resolved, got.Resolved)
	assert.Equal(t, available, got.Available)
	assert.Equal(t, domain.SelectorPin, got.SelectorKind)
	assert.True(t, got.UserInstalled)
	assert.True(t, installedAt.Equal(got.InstalledAt))

	projected, err := cat.GetManifest(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, "Second", projected.Name)
	assert.Equal(t, "Second readme", projected.Readme)
	require.NotEmpty(t, v.PutArrowFiles)
	assert.Equal(t, []byte("second"), v.PutArrowFiles[len(v.PutArrowFiles)-1].Content)
}

// ─── User-installed and last-used reach the read model ──────────────────────

// newReadModelCatalog builds a catalog over a real read model, so a test can
// read back what the projections wrote.
func newReadModelCatalog(t *testing.T) (arrowRepo.Arrow, asynx.Asynx[domain.Arrow]) {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	cat, err := arrowRepo.New(db, axArrow, &mocks.Vault{}, nil, nil)
	require.NoError(t, err)
	return cat, axArrow
}

func seedDependencyRow(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := axArrow.SendWait(context.Background(), arrowcmds.AddArrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "Dep"},
	})
	require.NoError(t, err)
}

func listedNamespaces(views []models.ArrowView) []domain.Namespace {
	var out []domain.Namespace
	for _, view := range views {
		for _, version := range view.Versions {
			out = append(out, version.Namespace)
		}
	}
	return out
}

func TestProjectUserInstalled_ReachesTheReadModel(t *testing.T) {
	ns := testNs()
	cat, axArrow := newReadModelCatalog(t)
	seedDependencyRow(t, axArrow, ns)
	userInstalled := true

	before, err := cat.List(context.Background(), &userInstalled)
	require.NoError(t, err)
	require.Empty(t, before)

	_, err = axArrow.SendWait(context.Background(), arrowcmds.SetUserInstalled{Namespace: ns})
	require.NoError(t, err)

	after, err := cat.List(context.Background(), &userInstalled)
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{ns}, listedNamespaces(after))
}

func TestProjectLastUsed_ReachesTheReadModel(t *testing.T) {
	ns := testNs()
	cat, axArrow := newReadModelCatalog(t)
	seedDependencyRow(t, axArrow, ns)
	at := time.Unix(1_790_000_000, 0).UTC()

	_, err := axArrow.SendWait(context.Background(), arrowcmds.MarkLastUsed{Namespace: ns, LastUsedAt: at})
	require.NoError(t, err)

	views, err := cat.List(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, views, 1)
	require.Len(t, views[0].Versions, 1)
	assert.Equal(t, at.Unix(), views[0].Versions[0].Metadata.LastUsedAt.Unix())
}

// A row filed without the user-installed flag (a dependency, or a self row an
// earlier build swapped) is repaired by Adopt whether or not what it has
// installed changed, and the repair reaches the read model.
func TestAdopt_RowNotUserInstalled_IsRepaired(t *testing.T) {
	stored := domain.Resolved{Ref: "v1.1.0", Commit: "old111", Fingerprint: "old111"}
	testCases := []struct {
		name     string
		resolved domain.Resolved
	}{
		{name: "unchanged resolved", resolved: stored},
		{name: "advanced resolved", resolved: domain.Resolved{Ref: "v1.2.0", Commit: "new222", Fingerprint: "new222"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ns := domain.Namespace("github.com/rabbytesoftware/quiver.core@stable")
			db, err := adapterSQLite.OpenDB(":memory:")
			require.NoError(t, err)
			axArrow := newTestAsynxArrow(t)
			t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
			m := failOnNetworkManifold(t, &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Quiver"}})
			cat, err := arrowRepo.New(db, axArrow, &mocks.Vault{}, m, nil)
			require.NoError(t, err)
			_, err = axArrow.SendWait(context.Background(), arrowcmds.AddArrow{
				Namespace:    ns,
				ArrowMeta:    domain.ArrowMeta{Name: "Old"},
				SelectorKind: domain.SelectorChannel,
				Resolved:     stored,
			})
			require.NoError(t, err)

			require.NoError(t, cat.Adopt(context.Background(), ns, domain.SelectorChannel, tc.resolved, []byte("manifest"), "ARROW.md"))

			got, err := axArrow.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.True(t, got.UserInstalled)
			assert.Equal(t, tc.resolved, got.Resolved)
			userInstalled := true
			views, err := cat.List(context.Background(), &userInstalled)
			require.NoError(t, err)
			assert.Equal(t, []domain.Namespace{ns}, listedNamespaces(views))
		})
	}
}

// A refreshed preview reaches the desktop as a dependency-side upsert, which
// the library stream's default filter never delivers.
func TestNew_RefreshedManifest_IsBroadcastAsNotUserInstalled(t *testing.T) {
	ns := testNs()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	hub := &recordingHub{}
	cat, err := arrowRepo.New(db, axArrow, &mocks.Vault{
		GetArrowErr:  vault.ErrStale,
		GetArrowFile: vault.ManifestFile{Content: []byte("stale")},
	}, &mocks.Manifold{
		ParseArrowResult:     &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Stale"}},
		ResolveArrowResult:   &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Fresh"}},
		ResolveArrowRaw:      []byte("fresh"),
		ResolveArrowFilename: "ARROW.md",
	}, hub)
	require.NoError(t, err)

	_, err = cat.ResolveManifest(context.Background(), ns)
	require.NoError(t, err)

	require.Eventually(t, func() bool { return hub.count() == 1 }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted}, hub.kinds())
	assert.Equal(t, ns, hub.events[0].Namespace)
	assert.False(t, hub.events[0].UserInstalled)
}

func TestValidateManifest_Invalid_IsAnAnswer(
	t *testing.T,
) {
	m := &mocks.Manifold{ParseArrowErr: errors.New("bad manifest")}
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), nil, m)

	result, err := cat.ValidateManifest(context.Background(), []byte("bad"))

	require.NoError(t, err)
	assert.False(t, result.Valid)
	require.Len(t, result.Errors, 1)
	assert.Equal(t, "bad manifest", result.Errors[0].Message)
}

func TestArrowService_Add_ExecuteWithoutInstall_IsReady(
	t *testing.T,
) {
	ctx := context.Background()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	axRuntime := newTestAsynxRuntime(t)

	arrow := &domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "Execute Only"},
		Targets: map[domain.OS]domain.Target{
			domain.CurrentOS(): {
				Lifecycle: domain.TargetLifecycle{
					Execute: domainStep.StepList{domainStep.NewRunStep("Run", "true", false, "10s", true)},
				},
			},
		},
	}
	cat := arrowRepo.NewTestable(
		resolvesTo(ns, arrow), axArrow, nil, nil,
		arrowRepo.WithPreinstalledDetection(
			domain.CurrentOS(),
			func(_ context.Context, _ domain.Namespace, _ domainStep.StepList, _ map[string]string) error {
				return errors.New("no probe expected")
			},
			runtimeRepo.MarkPreinstalled(axRuntime),
			runtimeRepo.ForgetPreinstalled(axRuntime),
		),
	)

	require.NoError(t, cat.Add(ctx, ns))

	rt, err := axRuntime.Get(ctx, ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, rt.State)
}

const (
	switchFrom = domain.Namespace("github.com/u/r@stable")
	switchTo   = domain.Namespace("github.com/u/r@nightly")
)

var switchRelease = models.Release{
	SelectorKind: domain.SelectorPointerChannel,
	Target:       domain.Available{Ref: "nightly", Commit: "c9"},
	Manifest:     []byte("nightly"),
	Filename:     "ARROW.md",
}

type switchedCatalog struct {
	arrowRepo.Arrow
	hub    *recordingHub
	folder string
	vault  vault.Vault
}

func newSwitchedCatalog(
	t *testing.T,
) switchedCatalog {
	t.Helper()
	ctx := context.Background()
	folders, err := vault.New(t.TempDir(), t.TempDir(), time.Hour)
	require.NoError(t, err)
	require.NoError(t, folders.KeepFolders(ctx, nil, nil))
	t.Cleanup(func() { _ = folders.Close() })
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	releases := &mocks.Manifold{
		SnapshotResult: domain.RefSnapshot{Tags: map[string]string{"v1.0.0": "c1", "nightly": "c9"}},
		ParseArrowFn: func(content []byte) (*domain.Arrow, error) {
			return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: string(content)}}, nil
		},
		ResolveArrowAtCommitFn: func(_ context.Context, ns domain.Namespace, ref, _ string) (*domain.Arrow, []byte, string, error) {
			return &domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: ref}}, []byte(ref), "ARROW.md", nil
		},
	}
	hub := &recordingHub{}
	catalog, err := arrowRepo.New(db, newTestAsynxArrow(t), folders, releases, hub)
	require.NoError(t, err)
	t.Cleanup(func() { _ = catalog.Shutdown(ctx) })

	require.NoError(t, catalog.Add(ctx, switchFrom))
	folder, err := folders.WorkDir(ctx, switchFrom)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "world.sav"), []byte("a world"), 0o600))
	return switchedCatalog{Arrow: catalog, hub: hub, folder: folder, vault: folders}
}

func (c switchedCatalog) move(
	t *testing.T,
	count int,
) {
	t.Helper()
	moves := []func(ctx context.Context) error{
		func(ctx context.Context) error { return c.vault.Rehome(ctx, switchFrom, switchTo, c.ListRows) },
		func(ctx context.Context) error { return c.Retarget(ctx, switchFrom, switchTo, switchRelease) },
		func(ctx context.Context) error { return c.Remove(ctx, switchFrom) },
	}
	for _, move := range moves[:count] {
		require.NoError(t, move(context.Background()))
	}
}

func (c switchedCatalog) has(
	t *testing.T,
	names ...domain.Namespace,
) []bool {
	t.Helper()
	found := make([]bool, 0, len(names))
	for _, ns := range names {
		exists, err := c.Exists(context.Background(), ns)
		require.NoError(t, err)
		found = append(found, exists)
	}
	return found
}

func (c switchedCatalog) requireFilesOf(
	t *testing.T,
	ns domain.Namespace,
) {
	t.Helper()
	folder, err := c.vault.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	require.Equal(t, c.folder, folder)
	world, err := os.ReadFile(filepath.Join(folder, "world.sav"))
	require.NoError(t, err)
	require.Equal(t, "a world", string(world))
}

func TestRetarget_CoreStoppedAfterAnyMove_KeepsTheFiles(
	t *testing.T,
) {
	for done := range 4 {
		t.Run(fmt.Sprintf("%d moves done", done), func(t *testing.T) {
			ctx := context.Background()
			catalog := newSwitchedCatalog(t)
			catalog.move(t, done)

			require.NoError(t, catalog.vault.Rehome(ctx, switchFrom, switchTo, catalog.ListRows))
			require.NoError(t, catalog.Retarget(ctx, switchFrom, switchTo, switchRelease))
			removeErr := catalog.Remove(ctx, switchFrom)

			assert.Equal(t, done == 3, errors.Is(removeErr, apperrors.ErrNotFound))
			catalog.requireFilesOf(t, switchTo)
			assert.Equal(t, []bool{false, true}, catalog.has(t, switchFrom, switchTo))
		})
	}
}

func TestRetarget_OldVersionAddedAgain_StartsInAFolderOfItsOwn(
	t *testing.T,
) {
	ctx := context.Background()
	catalog := newSwitchedCatalog(t)
	catalog.move(t, 3)

	require.NoError(t, catalog.Add(ctx, switchFrom))
	added, err := catalog.vault.WorkDir(ctx, switchFrom)
	require.NoError(t, err)
	assert.Equal(t, catalog.folder+"~2", added)

	require.NoError(t, catalog.Remove(ctx, switchFrom))
	assert.NoDirExists(t, added)
	catalog.requireFilesOf(t, switchTo)
}

func TestRetarget_UndoneBeforeTheNewRow_KeepsTheFiles(
	t *testing.T,
) {
	ctx := context.Background()
	catalog := newSwitchedCatalog(t)
	require.NoError(t, catalog.vault.Rehome(ctx, switchFrom, switchTo, catalog.ListRows))

	require.NoError(t, catalog.vault.Rehome(ctx, switchTo, switchFrom, catalog.ListRows))

	catalog.requireFilesOf(t, switchFrom)
}

func TestRetarget_LiveMessages(
	t *testing.T,
) {
	ctx := context.Background()
	catalog := newSwitchedCatalog(t)
	require.NoError(t, catalog.Retarget(ctx, switchFrom, switchTo, switchRelease))
	require.NoError(t, catalog.Remove(ctx, switchFrom))

	catalog.hub.mu.Lock()
	defer catalog.hub.mu.Unlock()
	got := make([][]string, 0, len(catalog.hub.events))
	for _, evt := range catalog.hub.events[1:] {
		got = append(got, []string{fmt.Sprint(evt.Kind), evt.Namespace.String(), evt.Replaces.String()})
	}
	assert.Equal(t, [][]string{
		{fmt.Sprint(apphub.CatalogUpserted), switchTo.String(), switchFrom.String()},
		{fmt.Sprint(apphub.CatalogRemoved), switchFrom.String(), ""},
	}, got)
}

type announcements chan apphub.ArrowEvent

func (a announcements) BroadcastArrow(
	event apphub.ArrowEvent,
) {
	a <- event
}

func (a announcements) BroadcastArrowRuntime(
	_ domainRuntime.ArrowRuntime,
) {
}

func (a announcements) BroadcastCollection(
	_ apphub.CollectionEvent,
) {
}

func (a announcements) BroadcastDownloads(
	_ apphub.DownloadEvent,
) {
}

func TestNew_ARefreshedManifestIsAnnouncedWithItsStars(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	hub := make(announcements, 1)
	cat, err := arrowRepo.New(db, newTestAsynxArrow(t), &mocks.Vault{
		GetArrowErr:     vault.ErrStale,
		GetArrowFile:    vault.ManifestFile{Content: []byte("stale")},
		FindStarsResult: new(42),
	}, &mocks.Manifold{
		ParseArrowResult:   &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Stale"}},
		ResolveArrowResult: &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Fresh"}},
	}, hub)
	require.NoError(t, err)

	_, err = cat.ResolveManifest(context.Background(), testNs())

	require.NoError(t, err)
	assert.Equal(t, apphub.ArrowEvent{
		Kind:  apphub.CatalogUpserted,
		Arrow: domain.Arrow{Namespace: testNs(), ArrowMeta: domain.ArrowMeta{Name: "Fresh"}, Stars: new(42)},
	}, <-hub)
}

func holdingDetail(
	arrow domain.Arrow,
) *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(
			context.Context,
			domain.Namespace,
		) (*models.ArrowDetailView, error) {
			return &models.ArrowDetailView{Metadata: arrow}, nil
		},
		KnownStarsFn: func(
			context.Context,
			domain.Namespace,
		) (*int, time.Time) {
			return new(42), time.Time{}
		},
	}
}

func TestGetDetail_ShowsStars(
	t *testing.T,
) {
	testCases := []struct {
		name string
		row  *int
		want *int
	}{
		{name: "the row's own", row: new(120), want: new(120)},
		{name: "what a search found when the row has none", want: new(42)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			row := domain.Arrow{Namespace: testNs(), Stars: tc.row}
			cat := arrowRepo.NewTestable(holdingDetail(row), newTestAsynxArrow(t), nil, nil)

			view, err := cat.GetDetail(context.Background(), testNs())

			require.NoError(t, err)
			assert.Equal(t, &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: testNs(), Stars: tc.want}}, view)
		})
	}
}

func TestGetDetail_ChecksTheStarsOfACataloguedArrow(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	_, err := axArrow.SendWait(context.Background(), arrowcmds.AddArrow{Namespace: ns})
	require.NoError(t, err)
	r := holdingDetail(domain.Arrow{Namespace: ns})
	r.NeedsVersionCheckFn = func(
		context.Context,
		domain.Namespace,
		time.Time,
	) (bool, error) {
		return true, nil
	}
	r.ListRepositoryFn = func(
		context.Context,
		domain.Namespace,
	) ([]domain.Arrow, error) {
		return []domain.Arrow{{Namespace: ns}}, nil
	}
	hub := make(announcements, 1)
	m := &mocks.Manifold{RepoMetadataResult: domain.RepoMetadata{Stars: new(120)}}
	cat, err := arrowRepo.NewTestableProjecting(r, axArrow, &mocks.Vault{}, m, hub)
	require.NoError(t, err)
	before := time.Now()

	_, err = cat.GetDetail(context.Background(), ns)

	require.NoError(t, err)
	got := <-hub
	assert.Equal(t, new(120), got.Stars)
	assert.False(t, got.StarsCheckedAt.Before(before))
}

type heldFolders struct {
	*mocks.Vault

	asked chan struct{}
	letGo chan struct{}
}

func (h *heldFolders) Usage(
	context.Context,
	domain.Namespace,
) (diskusage.Usage, error) {
	h.asked <- struct{}{}
	<-h.letGo
	return diskusage.Usage{}, nil
}

func drainedAfter(
	drained chan<- time.Duration,
) *arrowMocks.AsynxArrow {
	return &arrowMocks.AsynxArrow{ShutdownFn: func(ctx context.Context) error {
		deadline, _ := ctx.Deadline()
		drained <- time.Until(deadline)
		return ctx.Err()
	}}
}

func holdAWalk(
	folders *heldFolders,
	axArrow *arrowMocks.AsynxArrow,
) arrowRepo.Arrow {
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, folders, nil)
	go func() { _ = cat.RecordUsage(context.Background(), testNs()) }()
	return cat
}

func holdAStarCheck(
	folders *heldFolders,
	axArrow *arrowMocks.AsynxArrow,
) arrowRepo.Arrow {
	r := holdingDetail(domain.Arrow{Namespace: testNs(), Stars: new(100)})
	r.NeedsVersionCheckFn = func(context.Context, domain.Namespace, time.Time) (bool, error) { return true, nil }
	r.ListRepositoryFn = func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
		folders.asked <- struct{}{}
		<-folders.letGo
		return nil, nil
	}
	cat := arrowRepo.NewTestable(r, axArrow, folders, &mocks.Manifold{})
	_, _ = cat.GetDetail(context.Background(), testNs())
	return cat
}

func TestShutdown_WhatDoesNotEndLeavesHalfTheTimeToDrain(
	t *testing.T,
) {
	tests := map[string]func(
		folders *heldFolders,
		axArrow *arrowMocks.AsynxArrow,
	) arrowRepo.Arrow{
		"a walk":       holdAWalk,
		"a star check": holdAStarCheck,
	}
	for name, hold := range tests {
		t.Run(name, leavingHalfTheTime(hold))
	}
}

func leavingHalfTheTime(
	hold func(
		folders *heldFolders,
		axArrow *arrowMocks.AsynxArrow,
	) arrowRepo.Arrow,
) func(t *testing.T) {
	return func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) { checkHalfTheTime(t, hold) })
	}
}

func checkHalfTheTime(
	t *testing.T,
	hold func(
		folders *heldFolders,
		axArrow *arrowMocks.AsynxArrow,
	) arrowRepo.Arrow,
) {
	drained := make(chan time.Duration, 1)
	folders := &heldFolders{Vault: &mocks.Vault{}, asked: make(chan struct{}, 1), letGo: make(chan struct{})}
	cat := hold(folders, drainedAfter(drained))
	<-folders.asked
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := cat.Shutdown(ctx)

	require.NoError(t, err)
	assert.Equal(t, time.Second, <-drained)
	close(folders.letGo)
}

func TestRemove_NotFound(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err := cat.Remove(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestRemove_AbsentRuntime_Success(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	ns := testNs()

	_, err := axArrow.Send(context.Background(), addArrowCmd(ns))
	require.NoError(t, err)

	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err = cat.Remove(context.Background(), ns)
	require.NoError(t, err)

	exists, err := axArrow.Exists(context.Background(), ns.String())
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestRemove_NotFound_NoSeededArrow(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err := cat.Remove(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestRemove_ExistsError(
	t *testing.T,
) {
	axArrow := &arrowMocks.AsynxArrow{
		ExistsFn: func(
			ctx context.Context,
			id string,
		) (bool, error) {
			return false, errors.New("db error")
		},
	}
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)
	err := cat.Remove(context.Background(), testNs())
	require.Error(t, err)
}
