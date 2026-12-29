package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine"
)

// testAddArrowCmd is a minimal Command[domain.Arrow] used to drive newAsynx's
// wiring without reaching into the arrow repository's internal command package,
// which internal/app is not allowed to import.
type testAddArrowCmd struct {
	ns domain.Namespace
}

func (c testAddArrowCmd) AggregateID() string {
	return c.ns.String()
}

func (c testAddArrowCmd) EventName() string {
	return "arrow.added." + c.ns.String()
}

func (c testAddArrowCmd) ShouldSnapshot() bool {
	return true
}

func (c testAddArrowCmd) Validate(_ *domain.Arrow) error {
	return nil
}

func (c testAddArrowCmd) EmitEvent(_ *domain.Arrow) domain.Arrow {
	return domain.Arrow{Namespace: c.ns}
}

func newTestStores(t *testing.T) adapter.Stores {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	return adapter.Stores{Events: es, Snapshots: ss}
}

func TestNewAsynx_Success_BuildsUsableInstance(t *testing.T) {
	ax, err := newAsynx[domain.Arrow](newTestStores(t))
	require.NoError(t, err)
	ax.Ready()
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })

	ns := domain.Namespace("github.com/user/repo@v1")
	_, err = ax.Send(context.Background(), testAddArrowCmd{ns: ns})
	require.NoError(t, err)

	got, err := ax.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, ns, got.Namespace)
}

func TestNewAsynx_MissingEventStore_ReturnsError(t *testing.T) {
	stores := newTestStores(t)
	_, err := newAsynx[domain.Arrow](adapter.Stores{Snapshots: stores.Snapshots})
	assert.Error(t, err)
}

func TestNewAsynx_MissingSnapshotStore_ReturnsError(t *testing.T) {
	stores := newTestStores(t)
	_, err := newAsynx[domain.Arrow](adapter.Stores{Events: stores.Events})
	assert.Error(t, err)
}

func TestNewAsynx_CorruptionHook_FallsBackToColdReplay(t *testing.T) {
	stores := newTestStores(t)
	ax, err := newAsynx[domain.Arrow](stores)
	require.NoError(t, err)
	ax.Ready()
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })

	ns := domain.Namespace("github.com/user/corrupt@v1")
	require.NoError(t, stores.Snapshots.Put(context.Background(), ns.String(), 1, []byte("not-json")))

	_, err = ax.Get(context.Background(), ns.String())
	require.Error(t, err)
	assert.ErrorIs(t, err, asynxModels.ErrNotFound)
}

func TestNewAsynx_PanicHandler_RecoversSubscriberPanic(t *testing.T) {
	ax, err := newAsynx[domain.Arrow](newTestStores(t))
	require.NoError(t, err)
	ax.Ready()
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })

	ns := domain.Namespace("github.com/user/panics@v1")
	_, err = ax.Subscribe(
		"arrow.added."+ns.String(),
		func(_ context.Context, _ asynxModels.Event[domain.Arrow]) {
			panic("boom")
		},
	)
	require.NoError(t, err)

	_, err = ax.Send(context.Background(), testAddArrowCmd{ns: ns})
	require.NoError(t, err)

	ax.WaitPublish()
}

func TestContainer_Shutdown_NilRepositories_ReturnsNil(t *testing.T) {
	c := &Container{}

	require.NoError(t, c.Shutdown(context.Background()))
}

func TestContainer_Shutdown_DelegatesToRepositories(t *testing.T) {
	home := t.TempDir()

	engines, err := engine.New(context.Background(), engine.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engines.Shutdown(context.Background()) })

	adapters, err := adapter.New(adapter.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapters.Close() })

	c, err := New(engines, adapters, WithHomeDir(home))
	require.NoError(t, err)

	require.NoError(t, c.Shutdown(context.Background()))
	assert.Error(t, c.Shutdown(context.Background()),
		"the aggregates must report they are already drained on a second call")
}

func TestContainer_Shutdown_ClosesArrowsReadModel(t *testing.T) {
	home := t.TempDir()

	engines, err := engine.New(context.Background(), engine.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engines.Shutdown(context.Background()) })

	adapters, err := adapter.New(adapter.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapters.Close() })

	c, err := New(engines, adapters, WithHomeDir(home))
	require.NoError(t, err)

	sqlDB, err := c.arrowsDB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.PingContext(context.Background()))

	require.NoError(t, c.Shutdown(context.Background()))

	assert.Error(t, sqlDB.PingContext(context.Background()),
		"arrows.db must be closed once every aggregate has drained")
}

func TestDiscardRepos_ReleasesArrowsHandleAndRepositories(t *testing.T) {
	home := t.TempDir()

	engines, err := engine.New(context.Background(), engine.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engines.Shutdown(context.Background()) })

	adapters, err := adapter.New(adapter.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapters.Close() })

	c, err := New(engines, adapters, WithHomeDir(home))
	require.NoError(t, err)

	sqlDB, err := c.arrowsDB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.PingContext(context.Background()))

	discardRepos(c.repos, c.arrowsDB, c.deviceDB)

	assert.Error(t, sqlDB.PingContext(context.Background()),
		"a failed construction must release the arrows handle")
	assert.Error(t,
		c.repos.Collection.Follow(context.Background(), "github.com/org/repo", &domain.Collection{}, nil),
		"a failed construction must release the repositories it already built")

	// Releasing what is already released reports rather than panics.
	discardRepos(c.repos, c.arrowsDB, c.deviceDB)
}

func TestDiscardDB_UnusableHandle_DoesNotPanic(t *testing.T) {
	assert.NotPanics(t, func() { discardDB(&gormdb.DB{Config: &gormdb.Config{}}) })
}

func TestNew_CollectionStoreUnopenable_ReturnsError(t *testing.T) {
	home := t.TempDir()

	engines, err := engine.New(context.Background(), engine.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engines.Shutdown(context.Background()) })

	adapters, err := adapter.New(adapter.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapters.Close() })

	storePath, err := paths.StoreAt(home)
	require.NoError(t, err)
	// A directory where the collections database belongs fails the sqlite open
	// while leaving arrows.db openable, so New fails after taking that handle.
	require.NoError(t, os.Mkdir(filepath.Join(storePath, "collections.db"), 0o755))

	_, err = New(engines, adapters, WithHomeDir(home))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "app container: repositories")
}

func TestContainer_Shutdown_ArrowsDBUnusable_ReturnsCloseError(t *testing.T) {
	c := &Container{arrowsDB: &gormdb.DB{Config: &gormdb.Config{}}}

	err := c.Shutdown(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "close arrows db")
}

// release hands the container back the way the daemon does. Closing the
// adapters is not enough: the container opens arrows.db and collections.db
// itself, and only Shutdown owns those. An open SQLite file is one t.TempDir
// cannot remove on Windows, so a container a test builds is a container it has
// to shut down. Shutdown is safe to call twice, so tests may still call it
// themselves.
func release(
	t *testing.T,
	c *Container,
) {
	t.Helper()
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
}

// newContainer wires the real thing on a temp home: the container's job is to
// compose engines and adapters, and a stubbed engine would not exercise that.
func newContainer(t *testing.T) *Container {
	t.Helper()

	home := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	engines, err := engine.New(ctx, engine.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engines.Shutdown(context.Background()) })

	adapters, err := adapter.New(adapter.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapters.Close() })

	c, err := New(engines, adapters, WithHomeDir(home))
	require.NoError(t, err)
	release(t, c)
	return c
}

func TestNew_WiresEveryUsecase(t *testing.T) {
	c := newContainer(t)

	assert.NotNil(t, c.Arrow)
	assert.NotNil(t, c.Runtime)
	assert.NotNil(t, c.Collection)
	assert.NotNil(t, c.Search)
	assert.NotNil(t, c.Hub)
}

// TestNew_BuildsDiscoveryWhenVaultAndManifoldExist: a real engine container has
// both, so the discovery usecase must be there. It is nil only for a container
// built without them, which the repository layer already refuses to half-build.
func TestNew_BuildsDiscoveryWhenVaultAndManifoldExist(t *testing.T) {
	assert.NotNil(t, newContainer(t).Discovery)
}

func TestNew_MissingAdapters_ReturnsError(t *testing.T) {
	home := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	engines, err := engine.New(ctx, engine.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engines.Shutdown(context.Background()) })

	_, err = New(engines, &adapter.Container{}, WithHomeDir(home))
	require.Error(t, err)
}

// TestNew_UnusableHome_ReturnsError points the home at a regular file, so the
// store directory cannot be created and the container fails rather than
// starting half-built.
func TestNew_UnusableHome_ReturnsError(t *testing.T) {
	home := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	engines, err := engine.New(ctx, engine.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engines.Shutdown(context.Background()) })

	adapters, err := adapter.New(adapter.WithHomeDir(home))
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapters.Close() })

	notADir := filepath.Join(home, "file")
	require.NoError(t, os.WriteFile(notADir, []byte("x"), 0o600))

	_, err = New(engines, adapters, WithHomeDir(notADir))
	require.Error(t, err)
}

func TestContainer_StartAndShutdown(t *testing.T) {
	c := newContainer(t)

	ctx := context.Background()
	c.Start(ctx)

	require.NoError(t, c.Shutdown(ctx))
}

// StartRecommendation must reach the repository's scheduler; it is not part of
// Start so that a container built for a test never refreshes against a real host.
func TestContainer_StartRecommendation_StartsTheRepositoryScheduler(t *testing.T) {
	c := newContainer(t)
	rec := &ucmocks.MockRecommendation{}
	c.repos.Recommendation = rec

	c.StartRecommendation(context.Background())

	assert.Equal(t, 1, rec.StartCalls)
}

// TestContainer_Start_PromotesRunningBinaryToSelfPath verifies the boot
// wiring, not selfarrow's own logic (already covered by
// internal/app/selfarrow's unit tests): Start must copy the running test
// binary to <homeDir>/self/<binaryName> so a later launch from scratch (a
// reboot, or Desktop spawning a fresh sidecar) finds it there.
func TestContainer_Start_PromotesRunningBinaryToSelfPath(t *testing.T) {
	c := newContainer(t)

	c.Start(context.Background())

	binName := "quiver"
	if runtime.GOOS == "windows" {
		binName = "quiver.exe"
	}
	info, statErr := os.Stat(filepath.Join(c.homeDir, "self", binName))
	require.NoError(t, statErr)
	assert.Positive(t, info.Size())
}

// TestContainer_PromoteRunningBinary_UnwritableHome_LogsAndContinues checks
// the same contract EnsureRegistered already has: a failure here must never
// propagate, since promoteRunningBinary has no error return at all. homeDir
// points at a regular file, so selfarrow.PromoteRunningBinary's own
// self-path resolution fails, so the call must complete without panicking
// regardless.
func TestContainer_PromoteRunningBinary_UnwritableHome_LogsAndContinues(t *testing.T) {
	c := newContainer(t)
	notADir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notADir, []byte("x"), 0o600))
	c.homeDir = notADir

	assert.NotPanics(t, func() { c.promoteRunningBinary(context.Background()) })
}

// TestContainer_Start_SelfRegistrationFails_LogsAndContinues forces
// EnsureRegistered's own catalog calls to fail by closing the arrows
// read-model database out from under it before Start runs, the same
// real-failure technique (not a mock) TestContainer_Shutdown_ArrowsDBUnusable_ReturnsCloseError
// and TestContainer_PromoteRunningBinary_UnwritableHome_LogsAndContinues both
// use. A non-empty, non-"dev" version is required so EnsureRegistered does
// not no-op before ever reaching a catalog call. Start must still complete
// without panicking.
func TestContainer_Start_SelfRegistrationFails_LogsAndContinues(t *testing.T) {
	c := newContainer(t)
	c.version = "stable-25.9.2-test"
	require.NoError(t, c.closeArrowsDB())

	assert.NotPanics(t, func() { c.Start(context.Background()) })
}

func TestWithChannel_SetsOption(t *testing.T) {
	cfg := appOpts{}
	WithChannel("beta")(&cfg)
	assert.Equal(t, "beta", cfg.channel)
}

// drainProbe stands in for the runtime usecase and records, while Drain runs,
// whether the stores a commit writes to were still open.
type drainProbe struct {
	usecases.RuntimeUsecase
	container *Container
	drains    int
	storesUp  bool
	err       error
}

func (p *drainProbe) Drain(ctx context.Context) error {
	p.drains++
	sqlDB, err := p.container.arrowsDB.DB()
	if err != nil {
		return err
	}
	_, existsErr := p.container.repos.Arrow.Exists(ctx, domain.Namespace("github.com/u/r@v1"))
	p.storesUp = sqlDB.PingContext(ctx) == nil && existsErr == nil
	return p.err
}

func TestContainer_Shutdown_DrainsUpdateCommitsBeforeTheStoresClose(t *testing.T) {
	c := newContainer(t)
	probe := &drainProbe{RuntimeUsecase: c.Runtime, container: c}
	c.Runtime = probe

	require.NoError(t, c.Shutdown(context.Background()))

	assert.Equal(t, 1, probe.drains)
	assert.True(t, probe.storesUp, "update commits must drain while the aggregates and read models are open")
}

func TestContainer_Shutdown_DrainFailure_StillClosesEverything(t *testing.T) {
	c := newContainer(t)
	probe := &drainProbe{RuntimeUsecase: c.Runtime, container: c, err: context.DeadlineExceeded}
	c.Runtime = probe
	sqlDB, err := c.arrowsDB.DB()
	require.NoError(t, err)

	err = c.Shutdown(context.Background())

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Error(t, sqlDB.PingContext(context.Background()), "an abandoned drain must not keep the stores open")
}

func TestContainer_DrainUpdates(t *testing.T) {
	testCases := []struct {
		name    string
		runtime func(c *Container) usecases.RuntimeUsecase
		wantErr error
	}{
		{name: "no runtime usecase", runtime: func(*Container) usecases.RuntimeUsecase { return nil }},
		{name: "drains the runtime usecase", runtime: func(c *Container) usecases.RuntimeUsecase {
			return &drainProbe{RuntimeUsecase: c.Runtime, container: c}
		}},
		{name: "reports a drain that gave up", wantErr: context.DeadlineExceeded, runtime: func(c *Container) usecases.RuntimeUsecase {
			return &drainProbe{RuntimeUsecase: c.Runtime, container: c, err: context.DeadlineExceeded}
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := newContainer(t)
			c.Runtime = tc.runtime(c)

			err := c.DrainUpdates(context.Background())

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestRepoOptions_CarryTheVersionCheckInterval(t *testing.T) {
	assert.Empty(t, repoOptions(appOpts{}))

	cfg := appOpts{}
	WithVersionCheckInterval(0)(&cfg)

	assert.Len(t, repoOptions(cfg), 1)
}

func TestWithVersionAndCommit_SetOptions(t *testing.T) {
	cfg := appOpts{}
	WithVersion("26.5.1")(&cfg)
	WithCommit("abc123")(&cfg)

	assert.Equal(t, "26.5.1", cfg.version)
	assert.Equal(t, "abc123", cfg.commit)
}

func TestOpenLegacyDeviceDB_AbsentFile_ReturnsNil(t *testing.T) {
	db, err := openLegacyDeviceDB(t.TempDir())
	require.NoError(t, err)
	assert.Nil(t, db)
}

func TestOpenLegacyDeviceDB_UnstatablePath_ReturnsError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows reports a path under a file as not found")
	}
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	_, err := openLegacyDeviceDB(filepath.Join(blocker, "store"))
	require.Error(t, err)
}

func TestRetireLegacyDeviceDB(t *testing.T) {
	testCases := []struct {
		name         string
		withFile     bool
		wantMigrated bool
	}{
		{name: "no legacy database is a no-op"},
		{name: "legacy database is closed and set aside", withFile: true, wantMigrated: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var db *gormdb.DB
			if tc.withFile {
				var err error
				db, err = adapterSqlite.OpenDB(filepath.Join(dir, legacyDeviceDBFile))
				require.NoError(t, err)
				require.NoError(t, db.Exec("CREATE TABLE t (id INTEGER)").Error)
			}

			assert.Nil(t, retireLegacyDeviceDB(db, dir))

			_, err := os.Stat(filepath.Join(dir, legacyDeviceDBFile+".migrated"))
			assert.Equal(t, tc.wantMigrated, err == nil)
		})
	}
}

func TestRetireLegacyDeviceDB_FileGone_StillReleasesTheHandle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows cannot delete a file that is still open")
	}
	dir := t.TempDir()
	db, err := adapterSqlite.OpenDB(filepath.Join(dir, legacyDeviceDBFile))
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE t (id INTEGER)").Error)
	require.NoError(t, os.Remove(filepath.Join(dir, legacyDeviceDBFile)))

	assert.Nil(t, retireLegacyDeviceDB(db, dir))
}

func TestDiscardDB_Nil_IsANoOp(t *testing.T) {
	assert.NotPanics(t, func() { discardDB(nil) })
}

func TestRepoOptions_CarryTheAppWatchInterval(
	t *testing.T,
) {
	cfg := appOpts{}
	WithAppWatchInterval(time.Minute)(&cfg)

	assert.Equal(t, time.Minute, *cfg.appWatchInterval)
	assert.Len(t, repoOptions(cfg), 1)
}

func TestContainer_StopsWatchingAppsAndVersions(
	t *testing.T,
) {
	var stopped []string
	c := &Container{repos: &repositories.Container{
		Arrow: &ucmocks.MockArrow{StopWatchingVersionsFn: func() { stopped = append(stopped, "version checks") }},
		Runtime: &ucmocks.MockRuntime{
			MockRunning: ucmocks.MockRunning{StopWatchingAppsFn: func(
				context.Context,
			) {
				stopped = append(stopped, "apps")
			}},
		},
	}}

	c.stopWatchingApps(t.Context())
	c.stopWatchingVersions()

	assert.Equal(t, []string{"apps", "version checks"}, stopped)
}
