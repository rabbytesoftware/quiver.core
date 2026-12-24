package repositories

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"
	gormdb "gorm.io/gorm"

	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/cascade"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/collection"
	repoconfig "github.com/rabbytesoftware/quiver.core/internal/app/repositories/config"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/device"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/keepedge"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/keepfolder"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/keepusage"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/lookup"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/manifestrefresh"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/preinstalled"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/shelfconfig"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/pairingcode"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/recommendation"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	authdomain "github.com/rabbytesoftware/quiver.core/internal/domain/auth"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Container struct {
	Arrow          repoarrow.Arrow
	Runtime        runtime.Runtime
	Collection     collection.Collection
	Graph          graph.Graph
	Lifecycle      lifecycle.Lifecycle
	Cascade        cascade.Cascade
	Discovery      discovery.Discovery
	Recommendation recommendation.Recommendation
	Config         repoconfig.Config
	PairingCode    pairingcode.PairingCode
	Device         device.Device
	Downloads      downloadqueue.DownloadQueue
	usage          keepusage.KeepUsage
	folders        keepfolder.Folders
}

func New(
	db *gormdb.DB,
	axArrow asynx.Asynx[domain.Arrow],
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	axCollection asynx.Asynx[domain.Collection],
	collectionDBPath string,
	v vault.Vault,
	m manifold.Manifold,
	w wizardPkg.Wizard,
	surfaces surface.Surface,
	nb netbridge.Netbridge,
	transcript transcript.Transcript,
	os domain.OS,
	hub apphub.WebSocketHub,
	providers []provider.Provider,
	listRuntimeAggregates runtime.ListRuntimeAggregatesFn,
	axPairingCode asynx.Asynx[authdomain.PairingCode],
	axDevice asynx.Asynx[authdomain.Device],
	deviceDB *gormdb.DB,
	axDownload asynx.Asynx[downloadjob.Queue],
	downloadsRoot string,
	opts ...Option,
) (*Container, error) {
	cfg := resolveOpts(opts)
	cat, err := repoarrow.New(db, axArrow, v, m, hub, arrowOptions(w, axRuntime, os, cfg.versionCheckInterval)...)
	if err != nil {
		return nil, fmt.Errorf("repositories: arrow: %w", err)
	}

	g, err := graph.New(db, os, cat.ResolveManifest)
	if err != nil {
		return nil, fmt.Errorf("repositories: graph: %w", err)
	}

	coll, err := collection.NewFromDBPath(axCollection, collectionDBPath, v, m)
	if err != nil {
		return nil, fmt.Errorf("repositories: quiver: %w", err)
	}

	targets := manifestrefresh.NewUpdateTargets()
	rt, err := newRuntime(
		cat, axArrow, axRuntime, w, surfaces, nb, transcript, v, g, os, listRuntimeAggregates, targets.Lookup,
		cfg.appWatchInterval,
	)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: runtime: %w", err)
	}

	fc, err := cascade.New(db, rt.Forget)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: cascade: %w", err)
	}

	disc, err := newDiscovery(providers, m, v, cat)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: discovery: %w", err)
	}

	rec, err := newRecommendation(db, disc, v, cat)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: recommendation: %w", err)
	}

	pc, dev, err := newAuth(axPairingCode, axDevice, deviceDB)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: %w", err)
	}

	downloads, err := downloadqueue.New(axDownload)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: %w", err)
	}

	lc := lifecycle.New(cat, rt, g, v, nb, downloads, downloadsRoot)
	targets.Set(lc.UpdateTarget)

	c := &Container{
		Arrow:          cat,
		Runtime:        rt,
		Collection:     coll,
		Graph:          g,
		Lifecycle:      lc,
		Cascade:        fc,
		Discovery:      disc,
		Recommendation: rec,
		Config:         repoconfig.New(),
		PairingCode:    pc,
		Device:         dev,
		folders:        v,
		Downloads:      downloads,
	}

	if err := c.wire(); err != nil {
		discardCollection(coll)
		return nil, err
	}

	return c, nil
}

func newAuth(
	axPairingCode asynx.Asynx[authdomain.PairingCode],
	axDevice asynx.Asynx[authdomain.Device],
	deviceDB *gormdb.DB,
) (pc pairingcode.PairingCode, dev device.Device, err error) {
	pc, err = pairingcode.New(axPairingCode)
	if err != nil {
		return nil, nil, fmt.Errorf("pairingcode: %w", err)
	}
	dev, err = device.New(deviceDB, axDevice)
	if err != nil {
		return nil, nil, fmt.Errorf("device: %w", err)
	}
	return pc, dev, nil
}

func newRuntime(
	cat repoarrow.Arrow,
	axArrow asynx.Asynx[domain.Arrow],
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	surfaces surface.Surface,
	nb netbridge.Netbridge,
	transcript transcript.Transcript,
	v vault.Vault,
	g graph.Graph,
	os domain.OS,
	listRuntimeAggregates runtime.ListRuntimeAggregatesFn,
	updateTarget func(domain.Namespace) (domain.Available, bool),
	appWatchInterval *time.Duration,
) (runtime.Runtime, error) {
	return runtime.New(
		lookup.Arrow(axArrow),
		cat.Get,
		axRuntime,
		w,
		surfaces,
		nb,
		v,
		cat.MarkInstalled,
		cat.MarkUninstalled,
		cat.MarkLastUsed,
		lookup.Catalog(cat),
		os,
		listRuntimeAggregates,
		manifestrefresh.ManifestRefresh(cat, updateTarget),
		transcript,
		appWatchInterval,
	)
}

func arrowOptions(
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	os domain.OS,
	versionCheckInterval *time.Duration,
) []repoarrow.Option {
	opts := []repoarrow.Option{
		repoarrow.WithVersionOutdatedSync(runtime.SetVersionOutdated(axRuntime)),
	}
	if versionCheckInterval != nil {
		opts = append(opts, repoarrow.WithVersionCheckInterval(*versionCheckInterval))
	}

	return append(opts, preinstalled.Preinstalled(w, axRuntime, os)...)
}

func newDiscovery(
	providers []provider.Provider,
	m manifold.Manifold,
	v vault.Vault,
	cat repoarrow.Arrow,
) (discovery.Discovery, error) {
	if m == nil || v == nil {
		return nil, nil
	}

	search := config.GetSearch()

	return discovery.New(providers, m, v, lookup.Known(cat), discovery.Config{
		Topics:           metadata.GetDiscovery().Topics,
		PerProviderLimit: search.PerProviderLimit,
		FetchConcurrency: search.FetchConcurrency,
		Unmarked: discovery.UnmarkedConfig{
			MinStars:   search.Unmarked.MinStars,
			ProbeLimit: search.Unmarked.ProbeLimit,
		},
	})
}

func newRecommendation(
	db *gormdb.DB,
	disc discovery.Discovery,
	v vault.Vault,
	cat repoarrow.Arrow,
) (recommendation.Recommendation, error) {
	if disc == nil {
		return nil, nil
	}

	return recommendation.New(db, disc, v, lookup.Known(cat), shelfconfig.ShelfConfig(config.GetRecommendation()))
}

// discardCollection closes the collections database opened by NewFromDBPath when
// a later step of New fails, so a half-built container never leaves the file open
// with no owner.
func discardCollection(coll collection.Collection) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdown.DiscardTimeout)
	defer cancel()

	if err := coll.Shutdown(ctx); err != nil {
		slog.Warn("repositories: close collection store after failed construction", "err", err)
	}
}

func (c *Container) Shutdown(
	ctx context.Context,
) error {
	return shutdown.Split(ctx, "repositories", []shutdown.Phase{
		{Name: "recommendation shutdown", Run: c.shutdownRecommendation},
		{Name: "cascade shutdown", Run: c.Cascade.Shutdown},
		{Name: "runtime shutdown", Run: c.Runtime.Shutdown},
		{Name: "downloads shutdown", Run: c.Downloads.Shutdown},
		{Name: "usage shutdown", Run: c.shutdownUsage},
		{Name: "collection shutdown", Run: c.Collection.Shutdown},
		{Name: "arrow shutdown", Run: c.Arrow.Shutdown},
		{Name: "pairingcode shutdown", Run: c.PairingCode.Shutdown},
		{Name: "device shutdown", Run: c.Device.Shutdown},
	})
}

// shutdownRecommendation stops the refresh loop first: it reads through
// discovery and the vault, which must outlive it.
func (c *Container) shutdownRecommendation(
	ctx context.Context,
) error {
	if c.Recommendation == nil {
		return nil
	}
	return c.Recommendation.Shutdown(ctx)
}

// StartRecommendation launches the home refresh loop. It returns at once and the
// loop ends when ctx is cancelled. A container without recommendation does
// nothing.
func (c *Container) StartRecommendation(
	ctx context.Context,
) {
	if c.Recommendation == nil {
		return
	}
	c.Recommendation.Start(ctx)
}

func (c *Container) KeepFolder(
	ctx context.Context,
) {
	if err := keepfolder.KeepFolder(ctx, c.Arrow, c.Runtime, c.folders); err != nil {
		slog.ErrorContext(ctx, "repositories: folders of an earlier layout", "err", err)
	}
}

func (c *Container) KeepEdge(
	ctx context.Context,
) {
	if err := keepedge.KeepEdge(ctx, c.Arrow, c.Graph); err != nil {
		slog.ErrorContext(ctx, "repositories: dependency edges from the catalog", "err", err)
	}
}

// RecoverForgetCascade finishes any forget cascade a prior crash left pending.
// Call once at boot, before anything else touches the namespaces involved —
// mirrors runtimeRepository.Start's use of RecoverTransients
// (runtime/internal/recovery.go) for the same crash-recovery role on the other
// side of an arrow removal.
func (c *Container) RecoverForgetCascade(ctx context.Context) {
	if err := c.Cascade.Drain(ctx); err != nil {
		slog.ErrorContext(ctx, "repositories: forget cascade recovery", "err", err)
	}
}

// wireCallbacks runs before any other registration, so the dependency graph is
// the first reaction to every arrow event. The arrow repository invokes
// callbacks in registration order and only makes the arrow readable afterwards,
// which is what makes "readable in the catalog" imply "its edges exist".
func (c *Container) wireCallbacks() error {
	if err := c.Arrow.OnArrowAdded(func(ctx context.Context, ns domain.Namespace, a domain.Arrow) error {
		return c.Graph.SyncDependencies(ctx, ns, &a)
	}); err != nil {
		return fmt.Errorf("repositories: wire OnArrowAdded: %w", err)
	}

	if err := c.Arrow.OnArrowUpdated(func(ctx context.Context, ns domain.Namespace, a *domain.Arrow) error {
		return c.Graph.SyncDependencies(ctx, ns, a)
	}); err != nil {
		return fmt.Errorf("repositories: wire OnArrowUpdated: %w", err)
	}

	if err := c.Arrow.OnArrowRemoved(func(ctx context.Context, ns domain.Namespace) error {
		if err := c.Graph.RemoveDependencies(ctx, ns); err != nil {
			return err
		}
		return c.Cascade.Enqueue(ctx, ns)
	}); err != nil {
		return fmt.Errorf("repositories: wire OnArrowRemoved: %w", err)
	}

	return nil
}

func (c *Container) wireLifecycle() error {
	c.Arrow.HoldBadgeWhile(c.Lifecycle.HoldBadge)
	c.Arrow.GuardNames(c.Lifecycle.EnterName)

	if err := c.Lifecycle.Start(); err != nil {
		return fmt.Errorf("repositories: wire lifecycle: %w", err)
	}

	return nil
}

func (c *Container) wire() error {
	if err := c.wireCallbacks(); err != nil {
		return err
	}
	if err := c.wireLifecycle(); err != nil {
		return err
	}
	return c.wireUsage()
}

func (c *Container) wireUsage() error {
	c.usage = keepusage.New(c.Arrow)
	if err := c.Runtime.OnRuntimeEnded(c.usage.AfterRun); err != nil {
		return fmt.Errorf("repositories: wire usage: %w", err)
	}
	return nil
}

func (c *Container) shutdownUsage(
	ctx context.Context,
) error {
	if c.usage == nil {
		return nil
	}
	return c.usage.Shutdown(ctx)
}

func (c *Container) RegisterHubProjections(
	hub apphub.WebSocketHub,
) error {
	broadcastRuntime := func(
		_ context.Context,
		rt domainRuntime.ArrowRuntime,
	) {
		hub.BroadcastArrowRuntime(rt)
	}

	if err := c.Runtime.OnRuntimeBegun(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeBegun: %w", err)
	}

	if err := c.Runtime.OnRuntimeEndedDurable(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeEnded: %w", err)
	}

	if err := c.Runtime.OnRuntimeRecovered(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeRecovered: %w", err)
	}

	if err := c.Runtime.OnRuntimeDetached(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeDetached: %w", err)
	}

	if err := c.Runtime.OnRuntimeSurfaceSet(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeSurfaceSet: %w", err)
	}

	if err := c.Runtime.OnRuntimePIDRecorded(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimePIDRecorded: %w", err)
	}

	if err := c.Runtime.OnRuntimeOutdated(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeOutdated: %w", err)
	}

	if err := c.Runtime.OnRuntimeOutdatedCleared(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeOutdatedCleared: %w", err)
	}

	if err := c.Runtime.OnRuntimeStepAdvanced(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeStepAdvanced: %w", err)
	}

	if err := c.Runtime.OnSideChanged(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnSideChanged: %w", err)
	}

	if err := c.Runtime.OnRuntimePreinstalled(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimePreinstalled: %w", err)
	}

	if err := c.Runtime.OnRuntimeInherited(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeInherited: %w", err)
	}

	if err := c.Collection.OnCollectionFollowed(func(
		_ context.Context,
		q domain.Collection,
	) {
		hub.BroadcastCollection(apphub.CollectionEvent{Kind: apphub.CatalogUpserted, Collection: q})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnCollectionFollowed: %w", err)
	}

	if err := c.Collection.OnCollectionUnfollowed(func(
		_ context.Context,
		ns domain.Namespace,
	) {
		hub.BroadcastCollection(apphub.CollectionEvent{Kind: apphub.CatalogRemoved, Collection: domain.Collection{Namespace: ns}})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnCollectionUnfollowed: %w", err)
	}

	return c.registerDownloads(hub)
}

func (c *Container) registerDownloads(
	hub apphub.WebSocketHub,
) error {
	if err := c.Downloads.OnChanged(func(_ context.Context, queue downloadjob.Queue) {
		hub.BroadcastDownloads(apphub.DownloadEvent{Queue: queue})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnChanged: %w", err)
	}

	if err := c.Downloads.OnProgress(func(_ context.Context, id string, progress downloadjob.Progress) {
		hub.BroadcastDownloads(apphub.DownloadEvent{JobID: id, Progress: &progress})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnProgress: %w", err)
	}
	return nil
}
