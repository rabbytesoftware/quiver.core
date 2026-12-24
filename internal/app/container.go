package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	"github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/app/internal/legacydevice"
	"github.com/rabbytesoftware/quiver.core/internal/app/internal/readmodel"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	authdomain "github.com/rabbytesoftware/quiver.core/internal/domain/auth"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine"
)

type Container struct {
	Arrow      usecases.ArrowUsecase
	Runtime    usecases.RuntimeUsecase
	Download   usecases.DownloadUsecase
	Surface    usecases.SurfaceUsecase
	Collection usecases.CollectionUsecase
	Search     usecases.SearchUsecase
	// Discovery is nil when the container was built without a vault or a
	// manifold: there is nothing for a discovery pass to parse with or write
	// to, so the routes report it rather than half-running.
	Discovery usecases.DiscoveryUsecase
	Config    usecases.ConfigUsecase
	Auth      usecases.AuthUsecase
	Path      usecases.PathUsecase
	System    usecases.SystemUsecase
	// Home is nil when the container was built without discovery.
	Home usecases.HomeUsecase
	Hub  *hub.Hub

	repos    *repositories.Container
	arrowsDB *gormdb.DB
	deviceDB *gormdb.DB
	version  string
	commit   string
	channel  string
	homeDir  string
}

func (c *Container) Start(
	ctx context.Context,
) {
	c.repos.RecoverForgetCascade(ctx)
	c.Runtime.Start(ctx)
	c.promoteRunningBinary(ctx)
	channel := selfarrow.Channel(config.GetArrows().SelfUpdateChannel, c.channel)
	if err := selfarrow.EnsureRegistered(ctx, c.repos.Arrow, c.repos.Runtime, c.version, c.commit, channel); err != nil {
		slog.WarnContext(ctx, "app: self-registration failed", "err", err)
	}
	if err := c.repos.Lifecycle.StartJobs(ctx); err != nil {
		slog.ErrorContext(ctx, "app: the downloads did not start", "err", err)
	}
	c.repos.Arrow.WatchVersions(ctx)
}

// StartRecommendation launches the home refresh loop: it refreshes once at once
// if any shelf is missing or stale, then on its interval, until ctx is
// cancelled. It is separate from Start because only the daemon wants a
// background refresh; a container built for a test or a command must not reach a
// git host on its own.
func (c *Container) StartRecommendation(ctx context.Context) {
	c.repos.StartRecommendation(ctx)
}

func (c *Container) promoteRunningBinary(ctx context.Context) {
	exe, err := os.Executable()
	if err != nil {
		slog.WarnContext(ctx, "app: resolving running executable failed", "err", err)
		return
	}
	if err := selfarrow.PromoteRunningBinary(exe, c.homeDir); err != nil {
		slog.WarnContext(ctx, "app: promoting running binary failed", "err", err)
	}
}

func (c *Container) Shutdown(
	ctx context.Context,
) error {
	var errs []error

	c.stopWatchingVersions()

	if err := c.DrainUpdates(ctx); err != nil {
		errs = append(errs, fmt.Errorf("app container: %w", err))
	}

	if err := c.shutdownRepos(ctx); err != nil {
		errs = append(errs, err)
	}

	if err := readmodel.Close(c.arrowsDB); err != nil {
		errs = append(errs, fmt.Errorf("app container: close arrows db: %w", err))
	}

	if err := readmodel.Close(c.deviceDB); err != nil {
		errs = append(errs, fmt.Errorf("app container: close device db: %w", err))
	}

	return errors.Join(errs...)
}

// stopWatchingVersions ends the version check before anything drains: a
// check writes to both aggregates.
func (c *Container) stopWatchingVersions() {
	if c.repos == nil {
		return
	}
	c.repos.Arrow.StopWatchingVersions()
}

func (c *Container) DrainUpdates(
	ctx context.Context,
) error {
	if c.Runtime == nil {
		return nil
	}
	return errors.Join(c.stopJobs(ctx), c.Runtime.Drain(ctx))
}

func (c *Container) stopJobs(
	ctx context.Context,
) error {
	if c.repos == nil {
		return nil
	}
	return c.repos.Lifecycle.StopJobs(ctx)
}

func (c *Container) shutdownRepos(ctx context.Context) error {
	if c.repos == nil {
		return nil
	}
	return c.repos.Shutdown(ctx)
}

func discardRepos(
	repos *repositories.Container,
	arrowsDB *gormdb.DB,
	deviceDB *gormdb.DB,
) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdown.DiscardTimeout)
	defer cancel()

	if err := repos.Shutdown(ctx); err != nil {
		slog.Warn("app container: release repositories after failed construction", "err", err)
	}
	readmodel.Discard(arrowsDB)
	readmodel.Discard(deviceDB)
}

func New(
	engines *engine.Container,
	adapters *adapter.Container,
	opts ...Option,
) (*Container, error) {
	cfg := appOpts{}
	for _, o := range opts {
		o(&cfg)
	}

	os := domain.CurrentOS()

	storePath, err := resolveStorePath(cfg.homeDir)
	if err != nil {
		return nil, fmt.Errorf("app container: store path: %w", err)
	}

	axArrow, err := newAsynx[domain.Arrow](adapters.Arrow)
	if err != nil {
		return nil, fmt.Errorf("app container: asynx arrow: %w", err)
	}

	axRuntime, err := newAsynx[domainRuntime.ArrowRuntime](adapters.Runtime)
	if err != nil {
		return nil, fmt.Errorf("app container: asynx runtime: %w", err)
	}

	axCollection, err := newAsynx[domain.Collection](adapters.Quiver)
	if err != nil {
		return nil, fmt.Errorf("app container: asynx quiver: %w", err)
	}

	axDownload, downloadsRoot, err := newDownloads(adapters, cfg.homeDir)
	if err != nil {
		return nil, fmt.Errorf("app container: %w", err)
	}

	db, err := adapterSqlite.OpenDB(filepath.Join(storePath, "arrows.db"))
	if err != nil {
		return nil, fmt.Errorf("app container: open db: %w", err)
	}

	axPairingCode, axDevice, deviceDB, err := newAuthStores(adapters, storePath)
	if err != nil {
		readmodel.Discard(db)
		return nil, err
	}

	h := hub.NewHub()

	repos, err := repositories.New(
		db,
		axArrow,
		axRuntime,
		axCollection,
		filepath.Join(storePath, "collections.db"),
		engines.Vault,
		engines.Manifold,
		engines.Wizard,
		engines.Surface,
		engines.Netbridge,
		os,
		h,
		engines.Providers,
		listRuntimeAggregates(adapters.Runtime.Events),
		axPairingCode,
		axDevice,
		deviceDB,
		axDownload,
		downloadsRoot,
		repoOptions(cfg)...,
	)
	if err != nil {
		readmodel.Discard(db)
		readmodel.Discard(deviceDB)
		return nil, fmt.Errorf("app container: repositories: %w", err)
	}

	deviceDB = legacydevice.Retire(deviceDB, storePath)

	if err := repos.RegisterHubProjections(h); err != nil {
		discardRepos(repos, db, deviceDB)
		return nil, fmt.Errorf("app container: hub projections: %w", err)
	}

	uc, err := usecases.New(repos, engines.Manifold, engines.Vault, engines.Wizard, cfg.stop)
	if err != nil {
		discardRepos(repos, db, deviceDB)
		return nil, fmt.Errorf("app container: usecases: %w", err)
	}

	axArrow.Ready()
	axRuntime.Ready()
	axCollection.Ready()
	axPairingCode.Ready()
	axDevice.Ready()
	axDownload.Ready()

	container := assemble(cfg, uc, h, repos, db, deviceDB)
	container.Surface = usecases.NewSurfaceUsecase(uc.Runtime, engines.Surface)
	return container, nil
}

func assemble(
	cfg appOpts,
	uc *usecases.Container,
	h *hub.Hub,
	repos *repositories.Container,
	db *gormdb.DB,
	deviceDB *gormdb.DB,
) *Container {
	return &Container{
		Arrow:      uc.Arrow,
		Runtime:    uc.Runtime,
		Download:   uc.Download,
		Collection: uc.Collection,
		Search:     uc.Search,
		Discovery:  uc.Discovery,
		Config:     uc.Config,
		Auth:       uc.Auth,
		Path:       uc.Path,
		System:     uc.System,
		Home:       uc.Home,
		Hub:        h,
		repos:      repos,
		arrowsDB:   db,
		deviceDB:   deviceDB,
		version:    cfg.version,
		commit:     cfg.commit,
		channel:    cfg.channel,
		homeDir:    cfg.homeDir,
	}
}

// resolveStorePath mirrors every other homeDir/homeDirAt path pair in this
// codebase: an empty homeDir means no override, so it resolves against the
// process home instead of the empty string literally.
func resolveStorePath(homeDir string) (string, error) {
	if homeDir != "" {
		return paths.StoreAt(homeDir)
	}
	return paths.Store()
}

func newDownloads(
	adapters *adapter.Container,
	homeDir string,
) (ax bind.Bound[downloadjob.Queue], root string, err error) {
	ax, err = newAsynx[downloadjob.Queue](adapters.Download)
	if err != nil {
		return nil, "", fmt.Errorf("asynx download: %w", err)
	}
	root, err = resolveDownloadsPath(homeDir)
	if err != nil {
		return nil, "", fmt.Errorf("downloads path: %w", err)
	}
	return ax, root, nil
}

func resolveDownloadsPath(
	homeDir string,
) (string, error) {
	if homeDir != "" {
		return paths.DownloadsAt(homeDir)
	}
	return paths.Downloads()
}

// listRuntimeAggregates returns a ListRuntimeAggregatesFn backed by events,
// used by the runtime repository's crash-recovery pass to enumerate
// aggregates that predate this process.
func listRuntimeAggregates(
	events eventstoreSqlite.Store,
) func(ctx context.Context) ([]domain.Namespace, error) {
	return func(ctx context.Context) ([]domain.Namespace, error) {
		ids, err := events.ListAggregateIDs(ctx)
		if err != nil {
			return nil, fmt.Errorf("app: list runtime aggregates: %w", err)
		}
		out := make([]domain.Namespace, 0, len(ids))
		for _, id := range ids {
			out = append(out, domain.Namespace(id))
		}
		return out, nil
	}
}

func newAuthStores(
	adapters *adapter.Container,
	storePath string,
) (bind.Bound[authdomain.PairingCode], bind.Bound[authdomain.Device], *gormdb.DB, error) {
	axPairingCode, err := newAsynx[authdomain.PairingCode](adapters.PairingCode)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("app container: asynx pairingcode: %w", err)
	}

	axDevice, err := newAsynx[authdomain.Device](adapters.Device)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("app container: asynx device: %w", err)
	}

	deviceDB, err := legacydevice.Open(storePath)
	if err != nil {
		return nil, nil, nil, err
	}

	return axPairingCode, axDevice, deviceDB, nil
}

func newAsynx[T any](
	s adapter.Stores,
) (bind.Bound[T], error) {
	onDeliveryError := func(ctx context.Context, evt asynxModels.Event[T], err error, attempt int) {
		slog.ErrorContext(ctx, "asynx durable delivery failed",
			"aggregate", evt.AggregateID, "event", evt.EventName, "version", evt.Version,
			"attempt", attempt, "err", err)
	}
	onSnapshotError := func(ctx context.Context, evt asynxModels.Event[T], err error) {
		slog.WarnContext(ctx, "asynx snapshot write failed; the next read replays further",
			"aggregate", evt.AggregateID, "event", evt.EventName, "version", evt.Version, "err", err)
	}

	return bind.Build(asynx.New[T]().
		WithDeliveryErrorHandler(onDeliveryError).
		WithSnapshotErrorHandler(onSnapshotError).
		WithEventStore(s.Events).
		WithSnapshotStore(s.Snapshots).
		WithShardingOpts(asynx.ShardingOpts{
			Shards:     8,
			QueueDepth: 1000,
		}).
		WithCorruptionHook(func(err error) {
			slog.Error("asynx snapshot unreadable; falling back to cold replay", "err", err)
		}).
		WithPanicHandler(func(ctx context.Context, evt asynxModels.Event[T], p any) {
			slog.ErrorContext(ctx, "asynx projection panic; read model may be stale",
				"aggregate", evt.AggregateID, "event", evt.EventName, "version", evt.Version, "panic", p)
		}).
		WithPublishErrorHandler(func(ctx context.Context, evt asynxModels.Event[T], err error) {
			slog.ErrorContext(ctx, "asynx publish failed; event is durable but was not delivered",
				"aggregate", evt.AggregateID, "event", evt.EventName, "version", evt.Version, "err", err)
		}), s.Events)
}
