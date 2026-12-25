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
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/keepfolder"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/cascade"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/collection"
	repoconfig "github.com/rabbytesoftware/quiver.core/internal/app/repositories/config"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/device"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/pairingcode"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/recommendation"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/refresh"
	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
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
	JobMover       lifecycle.JobMover
	Cascade        cascade.Cascade
	Discovery      discovery.Discovery
	Recommendation recommendation.Recommendation
	Config         repoconfig.Config
	PairingCode    pairingcode.PairingCode
	Device         device.Device
	Downloads      downloadqueue.DownloadQueue
<<<<<<< HEAD
	usage          repoarrow.KeepUsage
	folders        keepfolder.Folders
=======
	usage          *keepusage.KeepUsage
>>>>>>> 0bde1c23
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
	deviceDBPath string,
	axDownload asynx.Asynx[downloadjob.Queue],
	downloadsRoot string,
	opts ...Option,
) (*Container, error) {
	cfg := resolveOpts(opts)
<<<<<<< HEAD
	c := &Container{Config: repoconfig.New(), folders: v}
	if err := c.openCatalog(db, axArrow, v, m, hub, os, arrowOptions(w, axRuntime, os, cfg.versionCheckInterval)); err != nil {
		return nil, fmt.Errorf("repositories: %w", err)
=======
	links, err := graph.NewLinks(db)
	if err != nil {
		return nil, fmt.Errorf("repositories: %w", err)
	}
	cat, err := repoarrow.New(db, axArrow, v, m, hub, arrowOptions(w, axRuntime, os, cfg.versionCheckInterval, links.ParentOf)...)
	if err != nil {
		return nil, fmt.Errorf("repositories: arrow: %w", err)
	}

	g, err := graph.New(db, os, cat.ResolveManifest, links)
	if err != nil {
		return nil, fmt.Errorf("repositories: graph: %w", err)
>>>>>>> 0bde1c23
	}

	coll, err := collection.NewFromDBPath(axCollection, collectionDBPath, v, m)
	if err != nil {
		return nil, fmt.Errorf("repositories: quiver: %w", err)
	}
	c.Collection = coll

	targets, switches := refresh.NewUpdateTargets(), refresh.NewSwitches()
	runs := func() (runtime.Runtime, error) {
		return newRuntime(
			c.Arrow, axArrow, axRuntime, w, surfaces, nb, transcript, v, c.Graph, os, listRuntimeAggregates, targets.Lookup,
			switches, cfg.appWatchInterval,
		)
	}
	err = inOrder(
		func() error { return c.openRuntime(db, runs) },
		func() error { return c.openSearch(db, providers, m, v) },
		func() error { return c.openAuth(axPairingCode, axDevice, deviceDBPath) },
		func() error { return c.openLifecycle(axDownload, downloadsRoot, v, nb, cfg.build) },
	)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: %w", err)
	}

<<<<<<< HEAD
	targets.Set(c.Lifecycle.UpdateTarget)
	switches.Set(c.Lifecycle.RefreshSwitch)
=======
	downloads, err := downloadqueue.New(axDownload)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: %w", err)
	}

	lc, isFree := lifecycle.New(cat, rt, g, downloads, cat, runtime.NewNames(w, v), downloadsRoot)
	targets.Set(lc.UpdateTarget)

	c := &Container{
		Arrow:          cat,
		Runtime:        rt,
		Collection:     coll,
		Graph:          g,
		Lifecycle:      lc,
		JobMover:       lifecycle.NewJobMover(downloads, isFree),
		Cascade:        fc,
		Discovery:      disc,
		Recommendation: rec,
		Config:         repoconfig.New(),
		PairingCode:    pc,
		Device:         dev,
		Downloads:      downloads,
	}

>>>>>>> 0bde1c23
	if err := c.wire(); err != nil {
		discardCollection(coll)
		return nil, err
	}
	return c, nil
}

func inOrder(
	steps ...func() error,
) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (c *Container) openCatalog(
	db *gormdb.DB,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	hub apphub.WebSocketHub,
	os domain.OS,
	opts []repoarrow.Option,
) error {
	cat, err := repoarrow.New(db, axArrow, v, m, hub, opts...)
	if err != nil {
		return fmt.Errorf("arrow: %w", err)
	}
	g, err := graph.New(db, os, cat.ResolveManifest)
	if err != nil {
		return fmt.Errorf("graph: %w", err)
	}
	c.Arrow, c.Graph = cat, g
	return nil
}

func (c *Container) openRuntime(
	db *gormdb.DB,
	runs func() (runtime.Runtime, error),
) error {
	rt, err := runs()
	if err != nil {
		return fmt.Errorf("runtime: %w", err)
	}
	fc, err := cascade.New(db, rt.Forget)
	if err != nil {
		return fmt.Errorf("cascade: %w", err)
	}
	c.Runtime, c.Cascade = rt, fc
	return nil
}

func (c *Container) openSearch(
	db *gormdb.DB,
	providers []provider.Provider,
	m manifold.Manifold,
	v vault.Vault,
) error {
	disc, err := newDiscovery(providers, m, v, c.Arrow)
	if err != nil {
		return fmt.Errorf("discovery: %w", err)
	}
	rec, err := newRecommendation(db, disc, v, c.Arrow)
	if err != nil {
		return fmt.Errorf("recommendation: %w", err)
	}
	c.Discovery, c.Recommendation = disc, rec
	return nil
}

func (c *Container) openLifecycle(
	axDownload asynx.Asynx[downloadjob.Queue],
	downloadsRoot string,
	v vault.Vault,
	nb netbridge.Netbridge,
	build selfarrow.Build,
) error {
	downloads, err := downloadqueue.New(axDownload)
	if err != nil {
		return err
	}
	c.Downloads = downloads
	follower := selfarrow.NewFollower(c.Arrow, c.Runtime, c.Config, build)
	c.Lifecycle = lifecycle.New(c.Arrow, c.Runtime, c.Graph, v, nb, downloads, downloadsRoot, follower)
	return nil
}

func (c *Container) openAuth(
	axPairingCode asynx.Asynx[authdomain.PairingCode],
	axDevice asynx.Asynx[authdomain.Device],
	deviceDBPath string,
) error {
	pc, err := pairingcode.New(axPairingCode)
	if err != nil {
		return fmt.Errorf("pairingcode: %w", err)
	}
	dev, err := device.NewFromDBPath(axDevice, deviceDBPath)
	if err != nil {
		return fmt.Errorf("device: %w", err)
	}
	c.PairingCode, c.Device = pc, dev
	return nil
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
	updateTarget func(
		ns domain.Namespace,
	) (domain.Available, bool),
	switches refresh.Switches,
	appWatchInterval *time.Duration,
) (runtime.Runtime, error) {
	return runtime.New(
		arrowIn(axArrow),
		cat.Get,
		axRuntime,
		w,
		surfaces,
		nb,
		v,
		cat.MarkInstalled,
		cat.MarkUninstalled,
		cat.MarkLastUsed,
<<<<<<< HEAD
		everyArrowIn(cat),
=======
		lookup.Dependents(g),
		g.ParentOf,
		lookup.Catalog(cat),
>>>>>>> 0bde1c23
		os,
		listRuntimeAggregates,
		refresh.ManifestRefresh(cat, updateTarget, switches),
		transcript,
		appWatchInterval,
		cat.RecordApp,
	)
}

<<<<<<< HEAD
=======
func arrowOptions(
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	os domain.OS,
	versionCheckInterval *time.Duration,
	parentOf repoarrow.ParentOfFn,
) []repoarrow.Option {
	opts := []repoarrow.Option{
		repoarrow.WithVersionOutdatedSync(runtime.SetVersionOutdated(axRuntime)),
		repoarrow.WithParentOf(parentOf),
	}
	if versionCheckInterval != nil {
		opts = append(opts, repoarrow.WithVersionCheckInterval(*versionCheckInterval))
	}

	return append(opts, preinstalled.Preinstalled(w, axRuntime, os)...)
}

>>>>>>> 0bde1c23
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

<<<<<<< HEAD
	return discovery.New(providers, m, v, knownTo(cat), discovery.Config{
=======
	return discovery.New(providers, m, v, lookup.Known(cat), lookup.Parents(cat), discovery.Config{
>>>>>>> 0bde1c23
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

	return recommendation.New(db, disc, v, knownTo(cat), recommendation.ConfigFrom(config.GetRecommendation()))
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
	if err := graph.KeepEdge(ctx, c.Arrow, c.Graph); err != nil {
		slog.ErrorContext(ctx, "repositories: dependency edges from the catalog", "err", err)
	}
}

func (c *Container) RecoverForgetCascade(
	ctx context.Context,
) {
	if err := c.Cascade.Drain(ctx); err != nil {
		slog.ErrorContext(ctx, "repositories: forget cascade recovery", "err", err)
	}
}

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

	if err := c.Arrow.OnArrowRemoved(c.forgetRow); err != nil {
		return fmt.Errorf("repositories: wire OnArrowRemoved: %w", err)
	}

	return nil
}

func (c *Container) forgetRow(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := c.Graph.RemoveDependencies(ctx, ns); err != nil {
		return fmt.Errorf("forget %s: %w", ns, err)
	}
	if err := c.Graph.UnlinkExtension(ctx, ns); err != nil {
		return fmt.Errorf("forget %s: %w", ns, err)
	}
	return c.Cascade.Enqueue(ctx, ns)
}

func (c *Container) wireLifecycle() error {
	c.Arrow.HoldBadgeWhile(c.Lifecycle.HoldBadge)
	forget := func(ctx context.Context, ns domain.Namespace) error {
		c.Lifecycle.ForgetInstalled(ctx, ns)
		return nil
	}
	if err := c.Arrow.OnArrowRemoved(forget); err != nil {
		return fmt.Errorf("repositories: wire OnArrowRemoved: %w", err)
	}
	c.Arrow.GuardNames(c.Lifecycle)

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

<<<<<<< HEAD
func (c *Container) wireUsage() error {
	c.usage = repoarrow.NewKeepUsage(c.Arrow)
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
=======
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
>>>>>>> 0bde1c23
