package repositories_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	appmocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	repositories "github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/lookup"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	authdomain "github.com/rabbytesoftware/quiver.core/internal/domain/auth"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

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
	return ax
}

func newTestAsynxPairingCode(t *testing.T) asynx.Asynx[authdomain.PairingCode] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[authdomain.PairingCode]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 2, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	return ax
}

func newTestAsynxDevice(t *testing.T) asynx.Asynx[authdomain.Device] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[authdomain.Device]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 2, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	return ax
}

func newTestAsynxDownload(
	t *testing.T,
) asynx.Asynx[downloadjob.Queue] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[downloadjob.Queue]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 2, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func newTestAsynxCollection(t *testing.T) asynx.Asynx[domain.Collection] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domain.Collection]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	return ax
}

func newTestContainer(
	t *testing.T,
) *repositories.Container {
	t.Helper()

	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	axPairingCode := newTestAsynxPairingCode(t)
	axDevice := newTestAsynxDevice(t)

	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
		_ = axPairingCode.Shutdown(context.Background())
		_ = axDevice.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db,
		axArrow,
		axRuntime,
		axCollection,
		":memory:",
		nil,
		nil,
		nil,
		nil,
		&mocks.Netbridge{},
		&mocks.Transcript{},
		domain.OSDarwinARM64,
		nil,
		nil,
		nil,
		axPairingCode,
		axDevice,
		db,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.NoError(t, err)
	return c
}

func newTestContainerWithVaultAndManifold(
	t *testing.T,
	v vault.Vault,
	m manifold.Manifold,
) *repositories.Container {
	t.Helper()

	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	return newTestContainerOn(t, db, v, m)
}

func newTestContainerOn(
	t *testing.T,
	db *gorm.DB,
	v vault.Vault,
	m manifold.Manifold,
) *repositories.Container {
	t.Helper()

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	axPairingCode := newTestAsynxPairingCode(t)
	axDevice := newTestAsynxDevice(t)

	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
		_ = axPairingCode.Shutdown(context.Background())
		_ = axDevice.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db,
		axArrow,
		axRuntime,
		axCollection,
		":memory:",
		v,
		m,
		nil,
		nil,
		&mocks.Netbridge{},
		&mocks.Transcript{},
		domain.OSDarwinARM64,
		nil,
		nil,
		nil,
		axPairingCode,
		axDevice,
		db,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.NoError(t, err)
	return c
}

// testFollowCmd drives the collection aggregate so a test can tell a live
// instance from a drained one by the error Send returns.
type testFollowCmd struct{ ns domain.Namespace }

func (c testFollowCmd) AggregateID() string                 { return c.ns.String() }
func (c testFollowCmd) EventName() string                   { return "collection.followed." + c.ns.String() }
func (c testFollowCmd) ShouldSnapshot() bool                { return true }
func (c testFollowCmd) Validate(_ *domain.Collection) error { return nil }

func (c testFollowCmd) EmitEvent(_ *domain.Collection) domain.Collection {
	return domain.Collection{Namespace: c.ns}
}

func TestNew_RuntimeWiringFails_ReleasesCollectionStore(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := newTestAsynxArrow(t)
	axCollection := newTestAsynxCollection(t)
	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
	})

	subscribeErr := errors.New("subscribe boom")
	axRuntime := &appmocks.AsynxRuntime{
		SubscribeFn: func(
			_ string,
			_ asynxModels.ProjectionHandler[domainRuntime.ArrowRuntime],
			_ ...asynxModels.SubscriptionOpt[domainRuntime.ArrowRuntime],
		) (string, error) {
			return "", subscribeErr
		},
	}

	require.NoError(t, axCollection.Preload(context.Background(), "github.com/org/live"))
	_, liveErr := axCollection.Send(context.Background(), testFollowCmd{ns: "github.com/org/live"})
	require.NoError(t, liveErr, "the same command must succeed while the aggregate is live")

	_, err = repositories.New(
		db, axArrow, axRuntime, axCollection, ":memory:",
		nil, nil, nil, nil,
		&mocks.Netbridge{},
		&mocks.Transcript{}, domain.OSDarwinARM64, nil, nil,
		nil, nil, nil, nil,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.Error(t, err)

	_, sendErr := axCollection.Send(context.Background(), testFollowCmd{ns: "github.com/org/drained"})
	assert.Error(t, sendErr,
		"the collection repository must be released when a later step of New fails")
}

func TestNew_Success_ReturnsNonNilContainer(t *testing.T) {
	c := newTestContainer(t)
	assert.NotNil(t, c)
	assert.NotNil(t, c.Arrow)
	assert.NotNil(t, c.Runtime)
	assert.NotNil(t, c.Collection)
	assert.NotNil(t, c.Graph)
	assert.NotNil(t, c.Cascade)
}

func TestNew_OnArrowAdded_TriggersSyncDependencies(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	axPairingCode := newTestAsynxPairingCode(t)
	axDevice := newTestAsynxDevice(t)

	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
		_ = axPairingCode.Shutdown(context.Background())
		_ = axDevice.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db,
		axArrow,
		axRuntime,
		axCollection,
		":memory:",
		nil,
		nil,
		nil,
		nil,
		&mocks.Netbridge{},
		&mocks.Transcript{},
		domain.OSDarwinARM64,
		nil,
		nil,
		nil,
		axPairingCode,
		axDevice,
		db,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.NoError(t, err)

	ns := domain.Namespace("github.com/user/myapp@v1.0.0")
	depNs := domain.Namespace("github.com/user/dep@v0.1.0")

	arrow := &domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "myapp"},
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {
				Tools: []domain.DependencyEdge{
					{Namespace: depNs, Constraint: "v0.1.0"},
				},
			},
		},
	}

	err = c.Graph.SyncDependencies(context.Background(), ns, arrow)
	require.NoError(t, err)

	requireDependents(t, c, depNs, ns)
}

func TestNew_OnArrowRemoved_TriggersRemoveDependencies(
	t *testing.T,
) {
	c := newTestContainer(t)

	ns := domain.Namespace("github.com/user/myapp@v1.0.0")
	depNs := domain.Namespace("github.com/user/dep@v0.1.0")

	arrow := &domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "myapp"},
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {
				Tools: []domain.DependencyEdge{
					{Namespace: depNs, Constraint: "v0.1.0"},
				},
			},
		},
	}

	require.NoError(t, c.Graph.SyncDependencies(context.Background(), ns, arrow))
	requireDependents(t, c, depNs, ns)

	require.NoError(t, c.Graph.RemoveDependencies(context.Background(), ns))

	requireDependents(t, c, depNs)
}

func TestRegisterHubProjections_WiresWithoutError(t *testing.T) {
	c := newTestContainer(t)

	hub := &stubHub{}
	err := c.RegisterHubProjections(hub)
	require.NoError(t, err)
}

type stubHub struct {
	arrowBroadcasts   atomic.Int32
	runtimeBroadcasts atomic.Int32
	quiverBroadcasts  atomic.Int32
	downloads         chan apphub.DownloadEvent
}

func (h *stubHub) BroadcastArrow(_ apphub.ArrowEvent) {
	h.arrowBroadcasts.Add(1)
}

func (h *stubHub) BroadcastArrowRuntime(_ domainRuntime.ArrowRuntime) {
	h.runtimeBroadcasts.Add(1)
}

func (h *stubHub) BroadcastCollection(_ apphub.CollectionEvent) {
	h.quiverBroadcasts.Add(1)
}

func (h *stubHub) BroadcastDownloads(
	e apphub.DownloadEvent,
) {
	h.downloads <- e
}

// ─── Shutdown ─────────────────────────────────────────────────────────────────

func shutdownRecorder(
	order *[]string,
	runtimeErr error,
) *repositories.Container {
	return &repositories.Container{
		Cascade: &ucmocks.MockCascade{ShutdownFn: func(_ context.Context) error {
			*order = append(*order, "cascade")
			return nil
		}},
		Runtime: &ucmocks.MockRuntime{ShutdownFn: func(_ context.Context) error {
			*order = append(*order, "runtime")
			return runtimeErr
		}},
		Downloads: &ucmocks.MockDownloadQueue{ShutdownFn: func(_ context.Context) error {
			*order = append(*order, "downloads")
			return nil
		}},
		Collection: &ucmocks.MockCollection{ShutdownFn: func(_ context.Context) error {
			*order = append(*order, "collection")
			return nil
		}},
		Arrow: &ucmocks.MockArrow{ShutdownFn: func(_ context.Context) error {
			*order = append(*order, "arrow")
			return nil
		}},
		PairingCode: &ucmocks.MockPairingCode{ShutdownFn: func(_ context.Context) error {
			*order = append(*order, "pairingcode")
			return nil
		}},
		Device: &ucmocks.MockDevice{ShutdownFn: func(_ context.Context) error {
			*order = append(*order, "device")
			return nil
		}},
	}
}

func TestContainer_Shutdown_DrainsRuntimeBeforeArrow(
	t *testing.T,
) {
	var order []string

	c := shutdownRecorder(&order, nil)

	require.NoError(t, c.Shutdown(context.Background()))
	assert.Equal(t, []string{"cascade", "runtime", "downloads", "collection", "arrow", "pairingcode", "device"}, order,
		"arrow must drain last among the arrow-related aggregates so a lost MarkInstalled cannot leave a ready runtime with no installed ref")
}

func TestContainer_Shutdown_RunsEveryPhaseDespiteFailure(
	t *testing.T,
) {
	var order []string
	drainErr := errors.New("drain boom")

	c := shutdownRecorder(&order, drainErr)

	err := c.Shutdown(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, drainErr)
	assert.Equal(t, []string{"cascade", "runtime", "downloads", "collection", "arrow", "pairingcode", "device"}, order,
		"a failed drain must not skip the remaining aggregates")
}

func TestContainer_Shutdown_CollectsEveryPhaseError(
	t *testing.T,
) {
	runtimeErr := errors.New("runtime boom")
	collectionErr := errors.New("collection boom")
	arrowErr := errors.New("arrow boom")

	c := &repositories.Container{
		Cascade:     &ucmocks.MockCascade{},
		Runtime:     &ucmocks.MockRuntime{ShutdownFn: func(_ context.Context) error { return runtimeErr }},
		Collection:  &ucmocks.MockCollection{ShutdownFn: func(_ context.Context) error { return collectionErr }},
		Arrow:       &ucmocks.MockArrow{ShutdownFn: func(_ context.Context) error { return arrowErr }},
		PairingCode: &ucmocks.MockPairingCode{},
		Device:      &ucmocks.MockDevice{},
		Downloads:   &ucmocks.MockDownloadQueue{},
	}

	err := c.Shutdown(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, runtimeErr)
	assert.ErrorIs(t, err, collectionErr)
	assert.ErrorIs(t, err, arrowErr)
}

func TestContainer_Shutdown_SlowRuntimeDrain_DoesNotStarveTheOthers(
	t *testing.T,
) {
	var collectionRan, arrowRan bool
	var collectionCtxErr, arrowCtxErr error

	c := &repositories.Container{
		Cascade: &ucmocks.MockCascade{},
		Runtime: &ucmocks.MockRuntime{ShutdownFn: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}},
		Collection: &ucmocks.MockCollection{ShutdownFn: func(ctx context.Context) error {
			collectionRan = true
			collectionCtxErr = ctx.Err()
			return nil
		}},
		Arrow: &ucmocks.MockArrow{ShutdownFn: func(ctx context.Context) error {
			arrowRan = true
			arrowCtxErr = ctx.Err()
			return nil
		}},
		PairingCode: &ucmocks.MockPairingCode{},
		Device:      &ucmocks.MockDevice{},
		Downloads:   &ucmocks.MockDownloadQueue{},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err := c.Shutdown(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded, "the runtime drain must report that it ran out of time")
	require.True(t, collectionRan, "the collection drain must run after the runtime drain overruns")
	require.True(t, arrowRan, "the arrow drain must run after the runtime drain overruns")
	assert.NoError(t, collectionCtxErr,
		"the collection drain must get a share of its own, not the one runtime spent")
	assert.NoError(t, arrowCtxErr,
		"the arrow drain must get a share of its own, not the one runtime spent")
}

func TestContainer_Shutdown_RealAggregates_DrainsAll(t *testing.T) {
	c := newTestContainer(t)

	require.NoError(t, c.Shutdown(context.Background()))

	err := c.Collection.Follow(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
		&domain.Collection{},
		nil,
	)
	assert.Error(t, err, "a drained aggregate must reject new commands")
}

// ─── RecoverForgetCascade ───────────────────────────────────────────────────────

func TestRecoverForgetCascade_DrainsTheCascade(t *testing.T) {
	var drained bool
	c := &repositories.Container{
		Cascade: &ucmocks.MockCascade{DrainFn: func(_ context.Context) error {
			drained = true
			return nil
		}},
	}

	c.RecoverForgetCascade(context.Background())
	assert.True(t, drained, "boot recovery must drain the cascade queue")
}

func TestRecoverForgetCascade_DrainError_DoesNotPanic(t *testing.T) {
	c := &repositories.Container{
		Cascade: &ucmocks.MockCascade{DrainFn: func(_ context.Context) error {
			return errors.New("drain boom")
		}},
	}

	assert.NotPanics(t, func() { c.RecoverForgetCascade(context.Background()) })
}

// ─── discovery wiring ────────────────────────────────────────────────────────

func newDiscoverableContainer(
	t *testing.T,
	providers []provider.Provider,
) (*repositories.Container, asynx.Asynx[domain.Arrow]) {
	t.Helper()

	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	axPairingCode := newTestAsynxPairingCode(t)
	axDevice := newTestAsynxDevice(t)

	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
		_ = axPairingCode.Shutdown(context.Background())
		_ = axDevice.Shutdown(context.Background())
	})

	root := t.TempDir()
	v, err := vault.New(filepath.Join(root, "vault"), filepath.Join(root, "namespaces"), time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	c, err := repositories.New(
		db,
		axArrow,
		axRuntime,
		axCollection,
		":memory:",
		v,
		&mocks.Manifold{
			ResolveArrowErr:  errors.New("not resolvable in this test"),
			ParseArrowResult: &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Pkg"}},
		},
		nil,
		nil,
		&mocks.Netbridge{},
		&mocks.Transcript{},
		domain.OSDarwinARM64,
		nil,
		providers,
		nil,
		axPairingCode,
		axDevice,
		db,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.NoError(t, err)
	return c, axArrow
}

// A container built without a vault or manifold cannot verify anything, so it
// has no discovery rather than a half-built one.
func TestNew_WithoutVaultOrManifold_HasNoDiscovery(t *testing.T) {
	assert.Nil(t, newTestContainer(t).Discovery)
}

func TestNew_WithVaultAndManifold_BuildsDiscovery(t *testing.T) {
	c, _ := newDiscoverableContainer(t, nil)
	assert.NotNil(t, c.Discovery)
}

// The catalog lookup handed to discovery must answer false for an unknown
// namespace rather than propagating the not-found error.
func TestDiscovery_UnknownCandidateIsNotFlaggedKnown(t *testing.T) {
	c, _ := newDiscoverableContainer(t, []provider.Provider{
		&stubSearchProvider{host: "github.com", candidates: []provider.Candidate{{
			Namespace:     domain.Namespace("github.com/acme/unknown"),
			Source:        "github.com",
			DefaultBranch: "main",
		}}},
	})

	outcome, err := c.Discovery.Discover(context.Background(), "unknown", func(discovery.Result) {})
	require.NoError(t, err)
	assert.Equal(t, 1, outcome.Found)
	// The stub manifold refuses to resolve, so the candidate is unproven.
	assert.Equal(t, 1, outcome.Skipped)
}

func TestDiscovery_CandidateInTheCatalogIsFlaggedKnown(
	t *testing.T,
) {
	c, axArrow := newDiscoverableContainer(t, nil)

	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	require.NoError(t, adoptPin(c, ns))
	axArrow.WaitPublish()

	known, err := lookup.Known(c.Arrow)(context.Background(), ns.BareNamespace())
	require.NoError(t, err)
	assert.True(t, known)

	missing, err := lookup.Known(c.Arrow)(
		context.Background(),
		domain.Namespace("github.com/user/absent"),
	)
	require.NoError(t, err)
	assert.False(t, missing)
}

type stubSearchProvider struct {
	host       string
	candidates []provider.Candidate
}

func (s *stubSearchProvider) Host() string { return s.host }

func (s *stubSearchProvider) CanSearch() bool { return true }

func (s *stubSearchProvider) Search(
	_ context.Context,
	_ provider.SearchRequest,
) ([]provider.Candidate, error) {
	return s.candidates, nil
}

func (s *stubSearchProvider) RawFileURL(
	_ domain.Namespace,
	_ string,
	_ string,
) (string, error) {
	return "", errNotSearch
}

func (s *stubSearchProvider) BlobFileURL(
	_ domain.Namespace,
	_ string,
	_ string,
) (string, error) {
	return "", nil
}

func (s *stubSearchProvider) OwnerAvatarURL(
	_ domain.Namespace,
) string {
	return ""
}

func (s *stubSearchProvider) RepoPageURL(
	_ domain.Namespace,
) string {
	return ""
}

func (s *stubSearchProvider) RepoMetadata(
	_ context.Context,
	_ domain.Namespace,
) (domain.RepoMetadata, error) {
	return domain.RepoMetadata{}, nil
}

func (s *stubSearchProvider) ReleaseAssets(
	_ context.Context,
	_ domain.Namespace,
	_ string,
) ([]domain.ReleaseAsset, error) {
	return nil, nil
}

func (s *stubSearchProvider) DefaultBranches() []string { return nil }

var errNotSearch = errors.New("stub provider: discovery never asks this")

// ─── Dependency edges are in place before an arrow can be acted on ───────────

// depArrow is an arrow whose only interesting property is that it depends on
// depNs for the platform the test container runs as.
func depArrow(
	ns domain.Namespace,
	depNs domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "parent"},
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {
				Tools: []domain.DependencyEdge{
					{Namespace: depNs, Constraint: depNs.Ref(), Type: domain.ToolDep},
				},
			},
		},
	}
}

// newAdoptingContainer is a container whose manifold parses every manifest
// to m's ParseArrowResult, so adoptPin can write any row without a remote.
func newAdoptingContainer(
	t *testing.T,
	arrow *domain.Arrow,
) (*repositories.Container, *mocks.Manifold) {
	t.Helper()
	m := &mocks.Manifold{ParseArrowResult: arrow}
	return newTestContainerWithVaultAndManifold(t, &mocks.Vault{}, m), m
}

// adoptPin writes ns's row as a pin of its own ref, from whatever manifest
// the container's manifold parses.
func adoptPin(
	c *repositories.Container,
	ns domain.Namespace,
) error {
	return c.Arrow.Adopt(context.Background(), ns, domain.SelectorPin, domain.Resolved{Ref: ns.Ref()}, []byte("manifest"), "ARROW.md")
}

func requireDependents(
	t *testing.T,
	c *repositories.Container,
	ns domain.Namespace,
	want ...domain.Namespace,
) {
	t.Helper()
	got, err := c.Graph.GetDependents(context.Background(), ns)
	require.NoError(t, err)
	require.ElementsMatch(t, want, got, "dependents of %s", ns)
}

func TestAdd_DependencyEdgesExistWhenAddReturns(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/parent@v1.0.0")
	depNs := domain.Namespace("github.com/user/dep@v0.1.0")
	c, _ := newAdoptingContainer(t, depArrow(ns, depNs))

	require.NoError(t, adoptPin(c, ns))

	requireDependents(t, c, depNs, ns)
}

// The catalog row is the other half of the same invariant: an arrow that can be
// read must already have its edges.
func TestAdd_ArrowIsReadableWhenAddReturns(t *testing.T) {
	ns := domain.Namespace("github.com/user/parent@v1.0.0")
	depNs := domain.Namespace("github.com/user/dep@v0.1.0")
	c, _ := newAdoptingContainer(t, depArrow(ns, depNs))

	require.NoError(t, adoptPin(c, ns))

	got, err := c.Arrow.Get(context.Background(), ns)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "parent", got.Name)
}

func TestAdvance_DependencyEdgesExistWhenAdvanceReturns(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/parent@v1.0.0")
	firstDep := domain.Namespace("github.com/user/dep-a@v0.1.0")
	secondDep := domain.Namespace("github.com/user/dep-b@v0.1.0")
	c, m := newAdoptingContainer(t, depArrow(ns, firstDep))

	require.NoError(t, adoptPin(c, ns))
	m.ParseArrowResult = depArrow(ns, secondDep)
	require.NoError(t, c.Arrow.Adopt(context.Background(), ns, domain.SelectorPin,
		domain.Resolved{Ref: ns.Ref(), Commit: "c2"}, []byte("manifest"), "ARROW.md"))

	requireDependents(t, c, firstDep)
	requireDependents(t, c, secondDep, ns)
}

func TestRemove_DependencyEdgesGoneWhenRemoveReturns(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/parent@v1.0.0")
	depNs := domain.Namespace("github.com/user/dep@v0.1.0")
	c, _ := newAdoptingContainer(t, depArrow(ns, depNs))

	require.NoError(t, adoptPin(c, ns))
	require.NoError(t, c.Arrow.Remove(context.Background(), ns))

	requireDependents(t, c, depNs)
	_, err := c.Arrow.Get(context.Background(), ns)
	require.Error(t, err)
}

// The edge rows carry the type the manifest declared, not a default. Two
// writers used to race for these rows with different contents, so which type
// was stored depended on which goroutine finished last.
func TestSyncDependencies_RecordsDeclaredDepType(t *testing.T) {
	ns := domain.Namespace("github.com/user/parent@v1.0.0")
	svcNs := domain.Namespace("github.com/user/svc@v0.1.0")

	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {
				Services: []domain.DependencyEdge{
					{Namespace: svcNs, Constraint: svcNs.Ref(), Type: domain.ServiceDep},
				},
			},
		},
	}
	c, _ := newAdoptingContainer(t, arrow)
	require.NoError(t, adoptPin(c, ns))

	dependents, err := c.Graph.GetDependents(context.Background(), svcNs)
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{ns}, dependents)
}

// Graph.Resolve must resolve the root manifest the same vault-cached way
// GetManifest/GetReadme/GetDetail do. Before this was wired through
// cat.ResolveManifest, an uncatalogued namespace's /dependencies call paid its
// own live manifold fetch even seconds after /manifest had just cached the
// exact same manifest.
func TestGetDependencies_UncataloguedNamespace_ReusesVaultCache(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.New(filepath.Join(dir, "vault"), filepath.Join(dir, "ns"), time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	ns := domain.Namespace("github.com/char2cs/crowbar@develop")
	arrow := &domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "crowbar"},
		Targets:   map[domain.OS]domain.Target{domain.OSDarwinARM64: {}},
	}

	var resolveCalls int32
	m := &mocks.Manifold{
		// ParseArrowResult backs the cache-hit path: the second call reads the
		// vault's cached bytes back through ParseArrow rather than ResolveArrow.
		ParseArrowResult: arrow,
		ResolveArrowFunc: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, []byte, string, error) {
			atomic.AddInt32(&resolveCalls, 1)
			return arrow, []byte("raw"), "ARROW.md", nil
		},
	}

	c := newTestContainerWithVaultAndManifold(t, v, m)

	// Mirrors GET /manifest: warms the vault cache with a live fetch.
	_, err = c.Arrow.ResolveManifest(context.Background(), ns)
	require.NoError(t, err)
	require.EqualValues(t, 1, atomic.LoadInt32(&resolveCalls))

	// Mirrors GET /dependencies for the same uncatalogued namespace: must
	// reuse the manifest /manifest just cached, not fetch it again.
	_, err = c.Graph.Resolve(context.Background(), ns)
	require.NoError(t, err)
	assert.EqualValues(t, 1, atomic.LoadInt32(&resolveCalls),
		"graph.Resolve must reuse the vault cache instead of a fresh manifold fetch")
}

// ─── wireCallbacks ───────────────────────────────────────────────────────────

func TestWireCallbacks_PropagatesRegistrationErrors(t *testing.T) {
	boom := errors.New("register failed")

	testCases := []struct {
		name  string
		arrow *ucmocks.MockArrow
	}{
		{
			name: "added",
			arrow: &ucmocks.MockArrow{
				OnArrowAddedFn: func(_ func(context.Context, domain.Namespace, domain.Arrow) error) error {
					return boom
				},
			},
		},
		{
			name: "updated",
			arrow: &ucmocks.MockArrow{
				OnArrowUpdatedFn: func(_ func(context.Context, domain.Namespace, *domain.Arrow) error) error {
					return boom
				},
			},
		},
		{
			name: "removed",
			arrow: &ucmocks.MockArrow{
				OnArrowRemovedFn: func(_ func(context.Context, domain.Namespace) error) error {
					return boom
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &repositories.Container{Arrow: tc.arrow}

			err := c.WireCallbacks()

			require.Error(t, err)
			assert.ErrorIs(t, err, boom)
		})
	}
}

// The wiring is what the invariant is made of, so the registered reactions have
// to reach the graph — and, for removal, the cascade queue — and in that order.
func TestWireCallbacks_RegisteredReactionsDriveGraphAndCascade(t *testing.T) {
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	var (
		added   func(context.Context, domain.Namespace, domain.Arrow) error
		updated func(context.Context, domain.Namespace, *domain.Arrow) error
		removed func(context.Context, domain.Namespace) error
	)

	arrow := &ucmocks.MockArrow{
		OnArrowAddedFn: func(fn func(context.Context, domain.Namespace, domain.Arrow) error) error {
			added = fn
			return nil
		},
		OnArrowUpdatedFn: func(fn func(context.Context, domain.Namespace, *domain.Arrow) error) error {
			updated = fn
			return nil
		},
		OnArrowRemovedFn: func(fn func(context.Context, domain.Namespace) error) error {
			removed = fn
			return nil
		},
	}

	var order []string
	syncErr := errors.New("sync failed")
	graphMock := &ucmocks.MockGraph{
		SyncDependenciesFn: func(_ context.Context, _ domain.Namespace, _ *domain.Arrow) error {
			order = append(order, "sync")
			return nil
		},
		RemoveDependenciesFn: func(_ context.Context, _ domain.Namespace) error {
			order = append(order, "remove edges")
			return nil
		},
	}
	cascadeMock := &ucmocks.MockCascade{
		EnqueueFn: func(_ context.Context, _ domain.Namespace) error {
			order = append(order, "enqueue cascade")
			return nil
		},
	}

	c := &repositories.Container{Arrow: arrow, Graph: graphMock, Cascade: cascadeMock}
	require.NoError(t, c.WireCallbacks())

	require.NoError(t, added(context.Background(), ns, domain.Arrow{Namespace: ns}))
	require.NoError(t, updated(context.Background(), ns, &domain.Arrow{Namespace: ns}))
	require.NoError(t, removed(context.Background(), ns))

	assert.Equal(t, []string{"sync", "sync", "remove edges", "enqueue cascade"}, order)

	// A graph that cannot drop the edges must stop the cascade: enqueueing the
	// runtime for forgetting would leave the edges pointing at an arrow nobody
	// owns.
	order = nil
	graphMock.RemoveDependenciesFn = func(_ context.Context, _ domain.Namespace) error {
		return syncErr
	}
	require.ErrorIs(t, removed(context.Background(), ns), syncErr)
	assert.Empty(t, order)
}

// ─── RegisterHubProjections ──────────────────────────────────────────────────

func TestRegisterHubProjections_PropagatesRegistrationErrors(
	t *testing.T,
) {
	boom := errors.New("register failed")

	runtimeHook := func(
		name string,
	) *ucmocks.MockRuntime {
		fail := func(
			_ func(
				context.Context,
				domainRuntime.ArrowRuntime,
			),
		) error {
			return boom
		}
		m := &ucmocks.MockRuntime{}
		switch name {
		case "begun":
			m.OnRuntimeBegunFn = fail
		case "ended":
			m.OnRuntimeEndedDurableFn = fail
		case "recovered":
			m.OnRuntimeRecoveredFn = fail
		case "detached":
			m.OnRuntimeDetachedFn = fail
		case "surface":
			m.OnRuntimeSurfaceSetFn = fail
		case "pid":
			m.OnRuntimePIDRecordedFn = fail
		case "outdated":
			m.OnRuntimeOutdatedFn = fail
		case "outdated cleared":
			m.OnRuntimeOutdatedClearedFn = fail
		case "step advanced":
			m.OnRuntimeStepAdvancedFn = fail
		case "preinstalled":
			m.OnRuntimePreinstalledFn = fail
		case "inherited":
			m.OnRuntimeInheritedFn = fail
		case "side changed":
			m.OnSideChangedFn = fail
		}
		return m
	}

	testCases := []struct {
		name       string
		downloads  ucmocks.MockDownloadQueue
		collection ucmocks.MockCollection
	}{
		{name: "begun"},
		{name: "ended"},
		{name: "recovered"},
		{name: "detached"},
		{name: "surface"},
		{name: "pid"},
		{name: "outdated"},
		{name: "outdated cleared"},
		{name: "step advanced"},
		{name: "preinstalled"},
		{name: "inherited"},
		{name: "side changed"},
		{
			name: "downloads changed",
			downloads: ucmocks.MockDownloadQueue{
				OnChangedFn: func(
					func(
						context.Context,
						downloadjob.Queue,
					),
				) error {
					return boom
				},
			},
		},
		{
			name: "downloads progressed",
			downloads: ucmocks.MockDownloadQueue{
				OnProgressFn: func(
					func(
						context.Context,
						string,
						downloadjob.Progress,
					),
				) error {
					return boom
				},
			},
		},
		{
			name: "collection followed",
			collection: ucmocks.MockCollection{
				OnCollectionFollowedFn: func(
					_ func(
						context.Context,
						domain.Collection,
					),
				) error {
					return boom
				},
			},
		},
		{
			name: "collection unfollowed",
			collection: ucmocks.MockCollection{
				OnCollectionUnfollowedFn: func(
					_ func(
						context.Context,
						domain.Namespace,
					),
				) error {
					return boom
				},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			c := &repositories.Container{
				Runtime:    runtimeHook(tc.name),
				Downloads:  &tc.downloads,
				Collection: &tc.collection,
			}

			err := c.RegisterHubProjections(&stubHub{})

			require.Error(t, err)
			assert.ErrorIs(t, err, boom)
		})
	}
}

func TestRegisterHubProjections_RegisteredHooksBroadcast(
	t *testing.T,
) {
	var (
		runtimeHooks   []func(context.Context, domainRuntime.ArrowRuntime)
		followedHook   func(context.Context, domain.Collection)
		unfollowedHook func(context.Context, domain.Namespace)
	)

	captureRuntime := func(
		fn func(
			context.Context,
			domainRuntime.ArrowRuntime,
		),
	) error {
		runtimeHooks = append(runtimeHooks, fn)
		return nil
	}

	runtimeMock := &ucmocks.MockRuntime{
		OnRuntimeBegunFn:           captureRuntime,
		OnRuntimeEndedDurableFn:    captureRuntime,
		OnRuntimeRecoveredFn:       captureRuntime,
		OnRuntimeDetachedFn:        captureRuntime,
		OnRuntimeSurfaceSetFn:      captureRuntime,
		OnRuntimePIDRecordedFn:     captureRuntime,
		OnRuntimeOutdatedFn:        captureRuntime,
		OnRuntimeOutdatedClearedFn: captureRuntime,
		OnRuntimeStepAdvancedFn:    captureRuntime,
		OnRuntimePreinstalledFn:    captureRuntime,
		MockSwitchedRuntime:        ucmocks.MockSwitchedRuntime{OnRuntimeInheritedFn: captureRuntime},
		MockRunning:                ucmocks.MockRunning{OnSideChangedFn: captureRuntime},
	}
	collectionMock := &ucmocks.MockCollection{
		OnCollectionFollowedFn: func(
			fn func(
				context.Context,
				domain.Collection,
			),
		) error {
			followedHook = fn
			return nil
		},
		OnCollectionUnfollowedFn: func(
			fn func(
				context.Context,
				domain.Namespace,
			),
		) error {
			unfollowedHook = fn
			return nil
		},
	}

	c := &repositories.Container{Runtime: runtimeMock, Collection: collectionMock, Downloads: &ucmocks.MockDownloadQueue{}}
	hub := &stubHub{}
	require.NoError(t, c.RegisterHubProjections(hub))

	require.Len(t, runtimeHooks, 12)
	for _, fn := range runtimeHooks {
		fn(context.Background(), domainRuntime.ArrowRuntime{})
	}
	assert.Equal(t, int32(12), hub.runtimeBroadcasts.Load())

	require.NotNil(t, followedHook)
	require.NotNil(t, unfollowedHook)
	followedHook(context.Background(), domain.Collection{})
	unfollowedHook(context.Background(), domain.Namespace("github.com/user/q"))
	assert.Equal(t, int32(2), hub.quiverBroadcasts.Load())
}

// ─── New: construction failures ──────────────────────────────────────────────

func TestNew_GraphFails_ReturnsError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE VIEW graph_dep_edges AS SELECT 1 as from_namespace").Error)

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db, axArrow, axRuntime, axCollection, ":memory:",
		nil, nil, nil, nil,
		&mocks.Netbridge{},
		&mocks.Transcript{}, domain.OSDarwinARM64, nil, nil,
		nil, nil, nil, nil,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.Error(t, err)
	assert.Nil(t, c)
}

var errSubscribeBoom = errors.New("subscribe boom")

func TestKeepEdge_DatabaseOfAnEarlierBuild_IsCompletedFromTheCatalog(
	t *testing.T,
) {
	const (
		game    = domain.Namespace("github.com/user/game@v1")
		javaOld = domain.Namespace("github.com/user/java@v17")
		javaNew = domain.Namespace("github.com/user/java@v21")
	)
	ctx := context.Background()
	db, err := adapterSQLite.OpenDB(filepath.Join(t.TempDir(), "store.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapterSQLite.CloseDB(db) })
	arrow := depArrow(game, javaOld)
	target := arrow.Targets[domain.OSDarwinARM64]
	target.Tools = append(target.Tools, domain.DependencyEdge{Namespace: javaNew, Constraint: "v21", Type: domain.ToolDep})
	arrow.Targets[domain.OSDarwinARM64] = target
	require.NoError(t, adoptPin(newTestContainerOn(t, db, &mocks.Vault{}, &mocks.Manifold{ParseArrowResult: arrow}), game))
	for _, statement := range []string{
		"DROP TABLE `graph_dep_edges`",
		"CREATE TABLE `graph_dep_edges` (`from_namespace` text,`from_version` text,`to_namespace` text," +
			"`to_version` text NOT NULL,`constraint` text NOT NULL,`dep_type` text NOT NULL," +
			"PRIMARY KEY (`from_namespace`,`from_version`,`to_namespace`))",
		"INSERT INTO `graph_dep_edges` VALUES ('github.com/user/game','v1','github.com/user/java','v21','v21','tool')",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}

	c := newTestContainerOn(t, db, &mocks.Vault{}, &mocks.Manifold{})
	before, err := c.Graph.GetDependents(ctx, javaNew)
	require.NoError(t, err)
	c.KeepEdge(ctx)

	assert.Equal(t, []domain.Namespace{game}, before)
	for _, java := range []domain.Namespace{javaOld, javaNew} {
		dependents, err := c.Graph.GetDependents(ctx, java)
		require.NoError(t, err)
		assert.Equal(t, []domain.Namespace{game}, dependents, "needs %s", java)
	}
}

func TestKeepFolder_OldNestedFolders_KeepTheirPlaces(
	t *testing.T,
) {
	const (
		outer = domain.Namespace("github.com/user/game@release")
		inner = domain.Namespace("github.com/user/game@release/1")
		added = domain.Namespace("github.com/user/game@release/2")
	)
	ctx := context.Background()
	home := t.TempDir()
	v, err := vault.New(t.TempDir(), home, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	db, err := adapterSQLite.OpenDB(filepath.Join(t.TempDir(), "store.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapterSQLite.CloseDB(db) })
	c := newTestContainerOn(t, db, v, &mocks.Manifold{ParseArrowResult: &domain.Arrow{}})
	adoptPins(t, c, []domain.Namespace{outer, inner, added})
	c.Runtime = &ucmocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return map[domain.Namespace]*domainRuntime.ArrowRuntime{outer: {}, inner: {}}[ns], nil
		},
	}
	require.NoError(t, os.MkdirAll(filepath.Join(home, inner.String()), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(home, added.String()), 0o700))

	c.KeepFolder(ctx)

	got := map[domain.Namespace]string{}
	for _, ns := range []domain.Namespace{outer, inner, added} {
		got[ns], err = v.WorkDir(ctx, ns)
		require.NoError(t, err)
	}
	assert.Equal(t, map[domain.Namespace]string{
		outer: filepath.Join(home, "github.com", "user", "game@release"),
		inner: filepath.Join(home, "github.com", "user", "game@release", "1"),
		added: filepath.Join(home, "github.com", "user", "game@release%2F2"),
	}, got)
}

func TestKeepAtStart_CatalogThatCannotBeRead_HoldsNoStartUp(
	t *testing.T,
) {
	c := newTestContainer(t)
	c.Arrow = &ucmocks.MockArrow{
		ListFn: func(context.Context, *bool) ([]models.ArrowView, error) { return nil, errors.New("disk full") },
	}

	assert.NotPanics(t, func() { c.KeepFolder(context.Background()) })
	assert.NotPanics(t, func() { c.KeepEdge(context.Background()) })
}

type aheadArrow struct {
	repoarrow.Arrow
	available domain.Available
}

func (a *aheadArrow) CheckAvailable(
	context.Context,
	domain.Namespace,
) (*domain.Available, error) {
	return &a.available, nil
}

type refusingRuntime struct {
	ucmocks.MockRuntime
	graph   graph.Graph
	watched domain.Namespace
	pending domainRuntime.DepSyncInfo
	refusal error
	log     []string
}

func (r *refusingRuntime) GetState(
	context.Context,
	domain.Namespace,
) (domain.ArrowState, error) {
	return domain.ArrowStateReady, nil
}

func (r *refusingRuntime) GetRuntime(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return &domainRuntime.ArrowRuntime{PendingDepSync: &r.pending}, nil
}

func (r *refusingRuntime) MarkOutdated(
	_ context.Context,
	_ domain.Namespace,
	added []domain.Namespace,
	removed []domain.Namespace,
) error {
	r.pending = domainRuntime.DepSyncInfo{AddedDeps: added, RemovedDeps: removed}
	return nil
}

func (r *refusingRuntime) BeginUpdate(
	context.Context,
	domainRuntime.RunOrder,
) error {
	return r.refusal
}

func (r *refusingRuntime) BeginUninstall(
	ctx context.Context,
	ns domain.Namespace,
	_ map[string]string,
) error {
	dependents, err := r.graph.GetDependents(ctx, r.watched)
	r.log = append(r.log, fmt.Sprintf("uninstall %s while %v need %s", ns, dependents, r.watched))
	return err
}

func manifestsAt(
	arrows map[string]*domain.Arrow,
) func(context.Context, domain.Namespace, string, string) (*domain.Arrow, []byte, string, error) {
	return func(_ context.Context, _ domain.Namespace, _, commit string) (*domain.Arrow, []byte, string, error) {
		return arrows[commit], []byte("manifest"), "ARROW.md", nil
	}
}

func TestUpdate_ThatNeverBegins_PutsTheEdgesBackBeforeItRetires(
	t *testing.T,
) {
	const (
		game    = domain.Namespace("github.com/user/game@v1")
		javaOld = domain.Namespace("github.com/user/java@v17")
		javaNew = domain.Namespace("github.com/user/java@v21")
	)
	ctx := context.Background()
	refusal := errors.New("refused")
	c, m := newAdoptingContainer(t, depArrow(game, javaOld))
	java := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "java"}}
	m.ResolveArrowAtCommitFn = manifestsAt(map[string]*domain.Arrow{
		"c1":  depArrow(game, javaOld),
		"c2":  depArrow(game, javaNew),
		"c17": java,
		"c21": java,
	})
	m.SnapshotResult = domain.RefSnapshot{Tags: map[string]string{"v17": "c17", "v21": "c21"}}
	require.NoError(t, c.Arrow.Adopt(ctx, game, domain.SelectorPin, domain.Resolved{Ref: "v1", Commit: "c1"}, []byte("manifest"), "ARROW.md"))
	_, err := c.Arrow.AddDependency(ctx, javaOld)
	require.NoError(t, err)
	runtime := &refusingRuntime{graph: c.Graph, watched: javaOld, refusal: refusal}
	ahead := &aheadArrow{Arrow: c.Arrow, available: domain.Available{Ref: "v1", Commit: "c2"}}

	jobs := lifecycle.New(ahead, runtime, c.Graph, nil, nil, c.Downloads, t.TempDir())
	job, queued, err := jobs.Update(ctx, game, nil)
	require.NoError(t, err)
	require.True(t, queued)
	ended := endOf(t, c, job.ID)
	jobs.StartJobs(ctx)
	require.Equal(t, downloadjob.StageFailed, <-ended)
	require.NoError(t, jobs.StopJobs(ctx))

	assert.Equal(t, []string{"uninstall github.com/user/java@v21 while [github.com/user/game@v1] need github.com/user/java@v17"}, runtime.log)
	requireDependents(t, c, javaNew)
}

func endOf(
	t *testing.T,
	c *repositories.Container,
	id string,
) <-chan downloadjob.Stage {
	t.Helper()
	ended := make(chan downloadjob.Stage, 1)
	require.NoError(t, c.Downloads.OnChanged(func(_ context.Context, queue downloadjob.Queue) {
		job, isKnown := queue.Find(id)
		if !isKnown || !job.Stage.Finished() {
			return
		}
		ended <- job.Stage
	}))
	return ended
}

func adoptPins(
	t *testing.T,
	c *repositories.Container,
	rows []domain.Namespace,
) {
	t.Helper()
	for _, ns := range rows {
		require.NoError(t, adoptPin(c, ns))
	}
}

func TestUninstall_IsRefusedOnlyForTheVersionThatIsNeeded(
	t *testing.T,
) {
	const (
		game    = domain.Namespace("github.com/user/game@v1")
		java    = domain.Namespace("github.com/user/java")
		javaOld = java + "@v17"
		javaNew = java + "@v21"
	)
	tests := []struct {
		name     string
		declared domain.Namespace
		others   []domain.Namespace
		asked    domain.Namespace
		refused  bool
	}{
		{name: "the version it names", declared: javaOld, asked: javaOld, refused: true},
		{name: "another version", declared: javaOld, asked: javaNew},
		{name: "no version named", declared: java, asked: javaOld, refused: true},
		{name: "no version named, and another one sorts first", declared: java, others: []domain.Namespace{javaNew}, asked: javaOld, refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, m := newAdoptingContainer(t, depArrow(game, tt.declared))
			require.NoError(t, adoptPin(c, game))
			m.ParseArrowResult = &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "java"}}
			adoptPins(t, c, append(tt.others, tt.asked))

			err := c.Lifecycle.Uninstall(context.Background(), tt.asked, nil)

			assert.Equal(t, tt.refused, errors.Is(err, apperrors.ErrDependentsExist), "error: %v", err)
		})
	}
}

func TestNew_ArrowFails_ReturnsError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := &appmocks.AsynxArrow{
		SubscribeFn: func(
			_ string,
			_ asynxModels.ProjectionHandler[domain.Arrow],
			_ ...asynxModels.SubscriptionOpt[domain.Arrow],
		) (string, error) {
			return "", errSubscribeBoom
		},
	}
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	t.Cleanup(func() {
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db, axArrow, axRuntime, axCollection, ":memory:",
		nil, nil, nil, nil,
		&mocks.Netbridge{},
		&mocks.Transcript{}, domain.OSDarwinARM64, nil, nil,
		nil, nil, nil, nil,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.Error(t, err)
	require.ErrorIs(t, err, errSubscribeBoom)
	assert.Nil(t, c)
}

func TestNew_CollectionFails_ReturnsError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db, axArrow, axRuntime, axCollection, t.TempDir(),
		nil, nil, nil, nil,
		&mocks.Netbridge{},
		&mocks.Transcript{}, domain.OSDarwinARM64, nil, nil,
		nil, nil, nil, nil,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.Error(t, err)
	assert.Nil(t, c)
}

func TestNew_PairingCodeFails_ReturnsError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db, axArrow, axRuntime, axCollection, ":memory:",
		nil, nil, nil, nil,
		&mocks.Netbridge{},
		&mocks.Transcript{}, domain.OSDarwinARM64, nil, nil,
		nil, nil, newTestAsynxDevice(t), db,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.Error(t, err)
	assert.Nil(t, c)
}

func TestNew_DeviceFails_ReturnsError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	axArrow := newTestAsynxArrow(t)
	axRuntime := newTestAsynxRuntime(t)
	axCollection := newTestAsynxCollection(t)
	t.Cleanup(func() {
		_ = axArrow.Shutdown(context.Background())
		_ = axRuntime.Shutdown(context.Background())
		_ = axCollection.Shutdown(context.Background())
	})

	c, err := repositories.New(
		db, axArrow, axRuntime, axCollection, ":memory:",
		nil, nil, nil, nil,
		&mocks.Netbridge{},
		&mocks.Transcript{}, domain.OSDarwinARM64, nil, nil,
		nil, newTestAsynxPairingCode(t), nil, db,
		newTestAsynxDownload(t), t.TempDir(),
	)
	require.Error(t, err)
	assert.Nil(t, c)
}

// ─── Adapters handed to the runtime ──────────────────────────────────────────

func TestDiscardCollection_LogsShutdownFailure(t *testing.T) {
	called := false
	repositories.DiscardCollection(&ucmocks.MockCollection{
		ShutdownFn: func(_ context.Context) error {
			called = true
			return errors.New("close failed")
		},
	})

	assert.True(t, called)
}

func TestRegisterHubProjections_DownloadsReachTheHub(
	t *testing.T,
) {
	hub := &stubHub{downloads: make(chan apphub.DownloadEvent, 2)}
	queue := downloadjob.Queue{Paused: true}
	progress := downloadjob.Progress{Received: 5}
	c := &repositories.Container{
		Runtime:    &ucmocks.MockRuntime{},
		Collection: &ucmocks.MockCollection{},
		Downloads: &ucmocks.MockDownloadQueue{
			OnChangedFn: func(react func(context.Context, downloadjob.Queue)) error {
				react(t.Context(), queue)
				return nil
			},
			OnProgressFn: func(react func(context.Context, string, downloadjob.Progress)) error {
				react(t.Context(), "job-1", progress)
				return nil
			},
		},
	}

	require.NoError(t, c.RegisterHubProjections(hub))

	assert.Equal(t, apphub.DownloadEvent{Queue: queue}, <-hub.downloads)
	assert.Equal(t, apphub.DownloadEvent{JobID: "job-1", Progress: &progress}, <-hub.downloads)
}

type measuredCatalog struct {
	ucmocks.MockArrow
	asked   chan domain.Namespace
	history []string
}

func (c *measuredCatalog) RecordUsage(
	ctx context.Context,
	ns domain.Namespace,
) error {
	c.asked <- ns
	<-ctx.Done()
	c.history = append(c.history, "the usage ended")
	return ctx.Err()
}

func (c *measuredCatalog) Shutdown(
	context.Context,
) error {
	c.history = append(c.history, "the arrow store closed")
	return nil
}

func TestWireUsage_ARunThatEndedWellIsMeasuredUntilTheStoreCloses(
	t *testing.T,
) {
	var order []string
	var ended func(context.Context, domainRuntime.ArrowRuntime)
	cat := &measuredCatalog{asked: make(chan domain.Namespace)}
	c := shutdownRecorder(&order, nil)
	c.Arrow = cat
	c.Runtime = &ucmocks.MockRuntime{OnRuntimeEndedFn: func(fn func(context.Context, domainRuntime.ArrowRuntime)) error {
		ended = fn
		return nil
	}}
	require.NoError(t, c.WireUsage())

	ended(context.Background(), domainRuntime.ArrowRuntime{Ref: "github.com/u/r@stable", LastReturn: &domainRuntime.Return{
		Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess,
	}})
	asked := <-cat.asked
	err := c.Shutdown(context.Background())

	require.NoError(t, err)
	assert.Equal(t, domain.Namespace("github.com/u/r@stable"), asked)
	assert.Equal(t, []string{"the usage ended", "the arrow store closed"}, cat.history)
}

func TestWireUsage_PropagatesRegistrationErrors(
	t *testing.T,
) {
	boom := errors.New("register failed")
	c := &repositories.Container{
		Arrow: &ucmocks.MockArrow{},
		Runtime: &ucmocks.MockRuntime{OnRuntimeEndedFn: func(func(context.Context, domainRuntime.ArrowRuntime)) error {
			return boom
		}},
	}

	require.ErrorIs(t, c.WireUsage(), boom)
}
