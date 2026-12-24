package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"time"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

// Container holds all engine-layer dependencies.
type Container struct {
	Vault     vault.Vault
	Manifold  manifold.Manifold
	Wizard    wizard.Wizard
	Netbridge netbridge.Netbridge
	DepTree   deptree.DepTree
	Surface   surface.Surface
	// Providers holds one entry per platform. Search is a capability, not an
	// entry requirement: a platform without a search API still answers where it
	// serves a raw file and which refs it defaults to, and discovery skips it.
	Providers []provider.Provider

	netbridgeEvents    io.Closer
	netbridgeSnapshots io.Closer
}

const defaultProviderTimeout = 10 * time.Second

// closeTimeout bounds one handle release. Nothing is in flight by the time the
// releases run, so it guards against a wedged close rather than being a budget
// any close is expected to spend.
const closeTimeout = 5 * time.Second

type engineOpts struct{ homeDir string }

// Option configures engine.New.
type Option func(*engineOpts)

// WithHomeDir overrides the home directory used for path resolution,
// bypassing the process-level HOME env var.
func WithHomeDir(dir string) Option {
	return func(o *engineOpts) { o.homeDir = dir }
}

func (c *Container) Start(ctx context.Context) {
	c.Vault.Start(ctx)
}

// Shutdown drains netbridge's aggregate, then releases every database handle
// this container opened: netbridge's events and snapshots, and the vault index.
//
// It must run after the app layer has drained: the runtime assembler allocates
// ports through netbridge and the arrow resolver writes manifests into the vault
// index, so an in-flight install still needs both. The vault releases last for
// the same reason within this layer — it is the handle the others might still
// reach through.
//
// The release runs whatever the drain did with ctx, including exhaust it. A
// close is local and immediate; skipping one because a sibling ran long is how a
// database file ends up outliving the process that opened it, which POSIX hides
// and Windows does not.
func (c *Container) Shutdown(ctx context.Context) error {
	drainErr := c.drain(ctx)
	return errors.Join(drainErr, c.release())
}

// drain flushes the netbridge aggregate under the caller's whole budget: it is
// the only step here that waits on anything.
func (c *Container) drain(ctx context.Context) error {
	if err := c.Netbridge.Shutdown(ctx); err != nil {
		return fmt.Errorf("engine container: netbridge shutdown: %w", err)
	}
	return nil
}

// release closes every handle, each under a bound of its own so one that wedges
// loses its turn rather than the handles after it.
func (c *Container) release() error {
	return shutdown.Sequence("engine container", []shutdown.Phase{
		{Name: "netbridge events close", Timeout: closeTimeout, Run: closePhase(c.netbridgeEvents)},
		{Name: "netbridge snapshots close", Timeout: closeTimeout, Run: closePhase(c.netbridgeSnapshots)},
		{Name: "vault close", Timeout: closeTimeout, Run: closePhase(c.Vault)},
	})
}

// closePhase adapts a closer to a shutdown phase, whose Run takes a context that
// releasing a handle has no use for.
func closePhase(cl io.Closer) func(ctx context.Context) error {
	return func(context.Context) error { return cl.Close() }
}

// New constructs all engines and returns a ready-to-use Container.
func New(ctx context.Context, opts ...Option) (*Container, error) {
	cfg := engineOpts{}
	for _, o := range opts {
		o(&cfg)
	}

	// Resolved before any store opens, so a failure here owes nothing a close.
	dirs, err := resolveDirs(cfg)
	if err != nil {
		return nil, fmt.Errorf("engine container: %w", err)
	}

	removeLeftClones(ctx, dirs.clones)

	es, err := sqlite.NewEventStore(filepath.Join(
		dirs.events,
		"netbridge.db",
	))
	if err != nil {
		return nil, fmt.Errorf("engine container: %w", err)
	}

	ss, err := sqlite.NewSnapshotStore(filepath.Join(
		dirs.events,
		"netbridge_snapshots.db",
	))
	if err != nil {
		shutdown.CloseAll(es)
		return nil, fmt.Errorf("engine container: %w", err)
	}

	nb, err := netbridge.New().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithDatabasePath(filepath.Join(dirs.store, "netbridge_ports.db")).
		Build(ctx)
	if err != nil {
		shutdown.CloseAll(es, ss)
		return nil, fmt.Errorf("engine container: netbridge: %w", err)
	}

	wiz, err := wizard.New(nil, config.GetArrows().ExtractMaxBytes, wizardOptions(cfg)...)
	if err != nil {
		abandonNetbridge(ctx, nb, es, ss)
		return nil, fmt.Errorf("engine container: wizard: %w", err)
	}

	fetchTimeout, err := time.ParseDuration(config.GetManifold().FetchTimeout)
	if err != nil {
		fetchTimeout = 30 * time.Second
	}

	// manifoldCacheTTL ties the manifold's own resolution cache
	// (Snapshot/ListChannels) to the exact same config value the
	// arrow store's drift-check throttle already reads
	// (internal/app/repositories/arrow/internal/store/store.go's
	// resolveVersionCheckTTL/defaultVersionCheckTTL) — not an independently
	// chosen constant that could silently drift out of step with it. Two
	// TTLs answering "how often may we ask upstream again" for what is, in
	// effect, the same question must move together: a cache whose staleness
	// window outlived that throttle would let a cache hit silently swallow
	// a recheck the throttle just said was due. The parse-with-fallback is
	// duplicated from store.go's own rather than shared through a helper —
	// this codebase already inlines this exact pattern once per call site
	// (see fetchTimeout just above) — but the fallback value (1h) must stay
	// identical to store.go's defaultVersionCheckTTL if either ever changes.
	manifoldCacheTTL := time.Hour
	if d, err := time.ParseDuration(config.GetArrows().VersionCheckTTL); err == nil && d > 0 {
		manifoldCacheTTL = d
	}

	vaultPath := metadata.GetVaultPath()
	namespacesPath := metadata.GetNamespacesPath()
	if cfg.homeDir != "" {
		vaultPath = metadata.GetVaultPathAt(cfg.homeDir)
		namespacesPath = metadata.GetNamespacesPathAt(cfg.homeDir)
	}

	providers, err := newProviders(metadata.GetPlatforms(), config.GetSearch())
	if err != nil {
		abandonNetbridge(ctx, nb, es, ss)
		return nil, fmt.Errorf("engine container: providers: %w", err)
	}

	// The vault opens last of everything fallible: it owns a database handle, and
	// building it before a step that can still fail would mean every one of those
	// failure paths owes it a close.
	v, err := vault.New(vaultPath, namespacesPath, 0)
	if err != nil {
		abandonNetbridge(ctx, nb, es, ss)
		return nil, fmt.Errorf("engine container: vault: %w", err)
	}

	return &Container{
		Vault:     v,
		Manifold:  manifold.New(fetchTimeout, hostLookup(providers), manifoldCacheTTL, manifold.WithCloneFolder(dirs.clones), manifold.WithFletcher(config.GetManifold().Fletcher.Enabled)),
		Wizard:    wiz,
		Netbridge: nb,
		DepTree:   deptree.New(),
		Surface:   surface.New(dirs.run),
		Providers: providers,

		netbridgeEvents:    es,
		netbridgeSnapshots: ss,
	}, nil
}

// abandonNetbridge releases what a Netbridge that was built holds when a later
// step of New fails: its drain, the read model database it opened, and the
// event and snapshot stores it was given.
func abandonNetbridge(
	ctx context.Context,
	nb netbridge.Netbridge,
	es io.Closer,
	ss io.Closer,
) {
	_ = nb.Shutdown(ctx)
	shutdown.CloseAll(es, ss)
}

// engineDirs are the directories the engines keep their state in.
type engineDirs struct {
	events string
	store  string
	run    string
	clones string
}

func resolveDirs(
	cfg engineOpts,
) (engineDirs, error) {
	events, store, run, clones := paths.Events, paths.Store, paths.Run, paths.Clones
	if cfg.homeDir != "" {
		events = func() (string, error) { return paths.EventsAt(cfg.homeDir) }
		store = func() (string, error) { return paths.StoreAt(cfg.homeDir) }
		run = func() (string, error) { return paths.RunAt(cfg.homeDir) }
		clones = func() (string, error) { return paths.ClonesAt(cfg.homeDir) }
	}

	var dirs engineDirs
	var err error
	if dirs.events, err = events(); err != nil {
		return dirs, fmt.Errorf("events dir: %w", err)
	}
	if dirs.store, err = store(); err != nil {
		return dirs, fmt.Errorf("store dir: %w", err)
	}
	if dirs.run, err = run(); err != nil {
		return dirs, fmt.Errorf("run dir: %w", err)
	}
	if dirs.clones, err = clones(); err != nil {
		return dirs, fmt.Errorf("clones dir: %w", err)
	}

	return dirs, nil
}

func removeLeftClones(
	ctx context.Context,
	folder string,
) {
	left, err := fns.List(ctx, folder)
	if err != nil {
		slog.WarnContext(ctx, "engine container: list the clones a Core left", "err", err)
	}
	for _, clone := range left {
		if err := fns.RemoveAll(ctx, filepath.Join(folder, filepath.Base(clone))); err != nil {
			slog.WarnContext(ctx, "engine container: remove a clone a Core left", "err", err)
		}
	}
}

func wizardOptions(
	cfg engineOpts,
) []wizard.Option {
	if cfg.homeDir == "" {
		return nil
	}
	return []wizard.Option{wizard.WithSandboxHome(cfg.homeDir)}
}

// hostLookup adapts the provider set into the lookup manifold asks its host
// questions through. It is the only place the two engines meet: manifold
// declares what it needs, the provider engine implements the equivalent, and
// neither imports the other.
func hostLookup(
	providers []provider.Provider,
) manifold.HostLookup {
	byHost := make(map[string]provider.Provider, len(providers))
	for _, p := range providers {
		byHost[p.Host()] = p
	}

	return func(ns domain.Namespace) (manifold.Host, bool) {
		p, ok := byHost[ns.Domain()]
		if !ok {
			return nil, false
		}
		return p, true
	}
}

func newProviders(
	platforms metadata.Platforms,
	search config.Search,
) ([]provider.Provider, error) {
	timeout, err := time.ParseDuration(search.ProviderTimeout)
	if err != nil {
		timeout = defaultProviderTimeout
	}

	return provider.FromPlatforms(platforms, provider.Config{
		Timeout: timeout,
	})
}
