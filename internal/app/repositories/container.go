package repositories

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/char2cs/asynx"
	gormdb "gorm.io/gorm"

	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/cascade"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/collection"
	repoconfig "github.com/rabbytesoftware/quiver.core/internal/app/repositories/config"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/device"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/pairingcode"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/recommendation"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/refresh"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	authdomain "github.com/rabbytesoftware/quiver.core/internal/domain/auth"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Container struct {
	Arrow      repoarrow.Arrow
	Runtime    runtime.Runtime
	Collection collection.Collection
	Graph      graph.Graph
	Lifecycle  lifecycle.Lifecycle
	Cascade    cascade.Cascade
	Discovery  discovery.Discovery
	// Recommendation is nil when Discovery is: it refreshes through it.
	Recommendation recommendation.Recommendation
	Config         repoconfig.Config
	PairingCode    pairingcode.PairingCode
	Device         device.Device
	usage          *repoarrow.KeepUsage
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
	os domain.OS,
	hub apphub.WebSocketHub,
	providers []provider.Provider,
	listRuntimeAggregates runtime.ListRuntimeAggregatesFn,
	axPairingCode asynx.Asynx[authdomain.PairingCode],
	axDevice asynx.Asynx[authdomain.Device],
	deviceDB *gormdb.DB,
	opts ...Option,
) (*Container, error) {
	cfg := resolveOpts(opts)
	cat, err := repoarrow.New(db, axArrow, v, m, hub, arrowOptions(w, axRuntime, os, cfg.versionCheckInterval)...)
	if err != nil {
		return nil, fmt.Errorf("repositories: arrow: %w", err)
	}

	// cat.ResolveManifest, not a raw asynx+manifold lookup: it is the same
	// vault-aware resolver GetManifest/GetReadme/GetDetail already resolve
	// through, so a manifest fetched once for one endpoint serves the graph
	// walk too instead of every /dependencies call paying its own live
	// manifold fetch for the same namespace.
	g, err := graph.New(db, os, cat.ResolveManifest)
	if err != nil {
		return nil, fmt.Errorf("repositories: graph: %w", err)
	}

	coll, err := collection.NewFromDBPath(axCollection, collectionDBPath, v, m)
	if err != nil {
		return nil, fmt.Errorf("repositories: quiver: %w", err)
	}

	targets := refresh.NewUpdateTargets()
	rt, err := newRuntime(cat, axArrow, axRuntime, w, surfaces, nb, v, g, os, listRuntimeAggregates, targets.Lookup)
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

	pc, err := pairingcode.New(axPairingCode)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: pairingcode: %w", err)
	}

	dev, err := device.New(deviceDB, axDevice)
	if err != nil {
		discardCollection(coll)
		return nil, fmt.Errorf("repositories: device: %w", err)
	}

	lc := lifecycle.New(cat, rt, g)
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
	}

	if err := c.wire(); err != nil {
		discardCollection(coll)
		return nil, err
	}

	return c, nil
}

func newRuntime(
	cat repoarrow.Arrow,
	axArrow asynx.Asynx[domain.Arrow],
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	surfaces surface.Surface,
	nb netbridge.Netbridge,
	v vault.Vault,
	g graph.Graph,
	os domain.OS,
	listRuntimeAggregates runtime.ListRuntimeAggregatesFn,
	updateTarget func(domain.Namespace) (domain.Available, bool),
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
		dependentsChecker(g),
		everyArrowIn(cat),
		os,
		listRuntimeAggregates,
		refresh.ManifestRefresh(cat, updateTarget),
	)
}

// dependentsChecker asks the graph whether anything still needs ns. No arrow is
// excluded: the runtime asks on behalf of nobody in particular.
func dependentsChecker(
	g graph.Graph,
) runtime.HasDependentsFn {
	return func(ctx context.Context, ns domain.Namespace) (bool, error) {
		return g.HasDependents(ctx, ns, domain.Namespace(""))
	}
}

// newDiscovery reads the search settings once, per CLAUDE.md §15.2, and gives
// the pipeline a catalog lookup so an arrow the machine already knows is
// flagged rather than dropped. Discovery cannot verify anything without a
// manifold to parse with and a vault to write to, so a container built without
// them has no discovery rather than a half-built one.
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

	return discovery.New(providers, m, v, knownTo(cat), discovery.Config{
		Topics:           metadata.GetDiscovery().Topics,
		PerProviderLimit: search.PerProviderLimit,
		FetchConcurrency: search.FetchConcurrency,
		Unmarked: discovery.UnmarkedConfig{
			MinStars:   search.Unmarked.MinStars,
			ProbeLimit: search.Unmarked.ProbeLimit,
		},
	})
}

// newRecommendation reads the recommendation settings once, per CLAUDE.md
// §15.2. It refreshes through discovery, so a container without discovery has no
// recommendation rather than one that can never fill.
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

// Shutdown drains every aggregate, blocking until in-flight commands have been
// persisted or ctx expires.
//
// Cascade drains first: its background goroutine calls Runtime.Forget, so it
// must finish (or be cut off) before Runtime itself shuts down underneath it.
//
// Runtime drains next and Arrow last. When an install finishes, the runtime
// reaction's onEnd writes arrow.MarkInstalled and only then commits
// EndExecution (runtime/internal/hooks.go). Draining Arrow first would lose
// MarkInstalled while EndExecution still commits, leaving a ready runtime whose
// arrow carries no installed ref — nothing reconciles that. Draining Runtime
// first makes EndExecution the write that fails instead, so the runtime stays
// in `installing`, which RecoverTransients re-drives on the next boot
// (runtime/internal/recovery.go).
//
// Every phase runs even when an earlier one fails, and each gets its own share of
// ctx rather than all three sharing it: an arrow whose process refuses to die
// makes the runtime drain spend the whole budget, and with a shared context
// Collection and Arrow would then be handed a dead one and skip their drain
// entirely — right before the adapters close the databases under them.
func (c *Container) Shutdown(ctx context.Context) error {
	return shutdown.Split(ctx, "repositories", []shutdown.Phase{
		{Name: "recommendation shutdown", Run: c.shutdownRecommendation},
		{Name: "cascade shutdown", Run: c.Cascade.Shutdown},
		{Name: "runtime shutdown", Run: c.Runtime.Shutdown},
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

func (c *Container) shutdownUsage(
	ctx context.Context,
) error {
	if c.usage == nil {
		return nil
	}
	return c.usage.Shutdown(ctx)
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

// wireLifecycle lets a version check hold the badge of a row whose update is
// settling, and subscribes the lifecycle's reactions to a runtime's end.
func (c *Container) wireLifecycle() error {
	c.Arrow.HoldBadgeWhile(c.Lifecycle.HoldBadge)

	if err := c.Lifecycle.Start(); err != nil {
		return fmt.Errorf("repositories: wire lifecycle: %w", err)
	}

	return nil
}

func (c *Container) wireUsage() error {
	c.usage = repoarrow.NewKeepUsage(c.Arrow)
	if err := c.Runtime.OnRuntimeEnded(c.usage.AfterRun); err != nil {
		return fmt.Errorf("repositories: wire usage: %w", err)
	}
	if err := c.Arrow.OnArrowAdded(c.usage.AfterAdding); err != nil {
		return fmt.Errorf("repositories: wire usage: %w", err)
	}
	if err := c.Arrow.OnArrowUpdated(c.usage.AfterAdvancing); err != nil {
		return fmt.Errorf("repositories: wire usage: %w", err)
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

func (c *Container) RegisterHubProjections(hub apphub.WebSocketHub) error {
	if err := c.Runtime.OnRuntimeBegun(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeBegun: %w", err)
	}

	if err := c.Runtime.OnRuntimeEndedDurable(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeEnded: %w", err)
	}

	if err := c.Runtime.OnRuntimeRecovered(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeRecovered: %w", err)
	}

	if err := c.Runtime.OnRuntimeDetached(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeDetached: %w", err)
	}

	if err := c.Runtime.OnRuntimeSurfaceSet(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeSurfaceSet: %w", err)
	}

	if err := c.Runtime.OnRuntimePIDRecorded(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimePIDRecorded: %w", err)
	}

	if err := c.Runtime.OnRuntimeOutdated(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeOutdated: %w", err)
	}

	if err := c.Runtime.OnRuntimeOutdatedCleared(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeOutdatedCleared: %w", err)
	}

	if err := c.Runtime.OnRuntimeStepAdvanced(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeStepAdvanced: %w", err)
	}

	if err := c.Runtime.OnRuntimePreinstalled(func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		hub.BroadcastArrowRuntime(rt)
	}); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimePreinstalled: %w", err)
	}

	if err := c.Collection.OnCollectionFollowed(func(_ context.Context, q domain.Collection) {
		hub.BroadcastCollection(apphub.CollectionEvent{Kind: apphub.CatalogUpserted, Collection: q})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnCollectionFollowed: %w", err)
	}

	if err := c.Collection.OnCollectionUnfollowed(func(_ context.Context, ns domain.Namespace) {
		hub.BroadcastCollection(apphub.CollectionEvent{Kind: apphub.CatalogRemoved, Collection: domain.Collection{Namespace: ns}})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnCollectionUnfollowed: %w", err)
	}

	return nil
}
