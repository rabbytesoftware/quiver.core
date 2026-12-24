package netbridge

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/char2cs/asynx"
	"github.com/char2cs/asynx/models"

	eventstore "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/projections"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/renewal"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type Builder struct {
	readModel     store.PortStore
	dbPath        string
	eventStore    models.Store
	snapshotStore models.SnapshotStore
	strategies    []strategies.Strategy
	forwarding    *bool
	portStart     int
	portEnd       int
	lease         time.Duration
	renewalTicks  <-chan time.Time
	clock         func() time.Time
}

const (
	defaultLease         = time.Hour
	renewalCheck         = 30 * time.Second
	strategyProbeTimeout = 5 * time.Second
)

func New() *Builder {
	return &Builder{}
}

// WithStore injects a custom store.PortStore.
// Intended for tests. Takes precedence over WithDatabasePath.
func (b *Builder) WithStore(
	s store.PortStore,
) *Builder {
	b.readModel = s
	return b
}

// WithDatabasePath keeps the port read model in a SQLite database at path, so
// it survives a restart alongside the event store it is projected from. Without
// it (or WithStore) the read model is in memory and starts empty on every
// process start while the port aggregates persist. Netbridge owns the opened
// database and closes it in Shutdown.
func (b *Builder) WithDatabasePath(
	path string,
) *Builder {
	b.dbPath = path
	return b
}

// WithEventStore injects the asynx event store used for command persistence.
// Required; Build returns an error if it is not set.
func (b *Builder) WithEventStore(
	es models.Store,
) *Builder {
	b.eventStore = es
	return b
}

// WithSnapshotStore injects the asynx snapshot store used for aggregate
// snapshots. Required; Build returns an error if it is not set.
func (b *Builder) WithSnapshotStore(
	ss models.SnapshotStore,
) *Builder {
	b.snapshotStore = ss
	return b
}

func (b *Builder) WithStrategies(
	s []strategies.Strategy,
) *Builder {
	b.strategies = s
	return b
}

func (b *Builder) WithLease(
	lease time.Duration,
) *Builder {
	b.lease = lease
	return b
}

func (b *Builder) WithRenewalTicks(
	ticks <-chan time.Time,
) *Builder {
	b.renewalTicks = ticks
	return b
}

func (b *Builder) WithClock(
	now func() time.Time,
) *Builder {
	b.clock = now
	return b
}

// WithEphemeralPortRange configures the range of ports to use for automatic
// allocation. If not set, falls back to configuration defaults (49152-65535).
func (b *Builder) WithEphemeralPortRange(
	start int,
	end int,
) *Builder {
	b.portStart = start
	b.portEnd = end
	return b
}

func (b *Builder) WithForwarding(
	enabled bool,
) *Builder {
	b.forwarding = &enabled
	return b
}

func (b *Builder) Build(
	_ context.Context,
) (Netbridge, error) {
	if b.eventStore == nil {
		return nil, fmt.Errorf("%w: %s", ErrBuildFailed, "missing EventStore")
	}
	if b.snapshotStore == nil {
		return nil, fmt.Errorf("%w: %s", ErrBuildFailed, "missing SnapshotStore")
	}
	rm, owned, err := b.resolveStore()
	if err != nil {
		return nil, err
	}
	ax, err := b.buildAggregate(rm)
	if err != nil {
		closeIfOwned(rm, owned)
		return nil, fmt.Errorf("%w: %w", ErrBuildFailed, err)
	}
	return b.assemble(ax, rm, owned), nil
}

func (b *Builder) assemble(
	ax asynx.Asynx[ports.PortAllocation],
	rm store.PortStore,
	owned bool,
) *netbridgeService {
	portStart, portEnd := b.resolvePortRange()
	lease := b.resolveLease()
	nb := &netbridgeService{
		ax:            ax,
		readModel:     rm,
		router:        router.New(b.discoverStrategies, lease, b.resolveClock()),
		forwards:      b.resolveForwarding(),
		ownsReadModel: owned,
		portStart:     portStart,
		portEnd:       portEnd,
		wanted:        make(map[int]struct{}),
		turns:         turn.New[int](),
		asking:        shutdown.NewGroup(),
	}
	nb.renewal = renewal.New(nb.renewAll, func() (<-chan time.Time, func()) {
		return b.openTicker(lease)
	})
	return nb
}

func (b *Builder) buildAggregate(
	rm store.PortStore,
) (asynx.Asynx[ports.PortAllocation], error) {
	builder := asynx.New[ports.PortAllocation]().
		WithEventStore(b.eventStore).
		WithSnapshotStore(b.snapshotStore).
		WithShardingOpts(asynx.ShardingOpts{
			Shards:     8,
			QueueDepth: 1000,
		})
	hosted, isHosted := rm.(store.HostedPortStore)
	if isHosted {
		return builder.WithSyncProjection(ports.AnyEvent, projections.SyncPortEvent(hosted)).Build()
	}
	ax, err := builder.Build()
	if err != nil {
		return nil, err
	}
	_, err = ax.Subscribe(ports.AnyEvent, projections.HandlePortEvent(rm))
	return ax, err
}

func (b *Builder) discoverStrategies(
	ctx context.Context,
) []strategies.Strategy {
	known := b.strategies
	if known == nil {
		known = []strategies.Strategy{strategies.NewUPnP(), strategies.NewNATPMP()}
	}
	return slices.DeleteFunc(slices.Clone(known), func(s strategies.Strategy) bool {
		return !probeStrategy(ctx, s)
	})
}

func probeStrategy(
	ctx context.Context,
	s strategies.Strategy,
) bool {
	ctx, cancel := context.WithTimeout(ctx, strategyProbeTimeout)
	defer cancel()
	return s.Available(ctx)
}

func (b *Builder) resolveLease() time.Duration {
	if b.lease > 0 {
		return b.lease
	}
	lease, err := time.ParseDuration(config.GetNetbridge().Lease)
	if err != nil || lease <= 0 {
		return defaultLease
	}
	return lease
}

func (b *Builder) resolveClock() func() time.Time {
	if b.clock != nil {
		return b.clock
	}
	return time.Now
}

func (b *Builder) openTicker(
	lease time.Duration,
) (ticks <-chan time.Time, stop func()) {
	if b.renewalTicks != nil {
		return b.renewalTicks, func() {}
	}
	ticker := time.NewTicker(min(max(lease/2, time.Second), renewalCheck))
	return ticker.C, ticker.Stop
}

// resolveStore returns the read model and whether Build opened it (and so
// Netbridge must close it).
func (b *Builder) resolveStore() (store.PortStore, bool, error) {
	if b.readModel != nil {
		return b.readModel, false, nil
	}
	if b.dbPath == "" {
		return store.NewPortMemory(), false, nil
	}

	hosted, ok := b.eventStore.(eventstore.Hosted)
	if ok {
		return b.openHostedStore(hosted)
	}

	rm, err := store.NewPortSQLite(b.dbPath)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrBuildFailed, err)
	}
	return rm, true, nil
}

func (b *Builder) openHostedStore(
	hosted eventstore.Hosted,
) (store.PortStore, bool, error) {
	rm, err := store.NewPortHosted(hosted.DB(), b.dbPath)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrBuildFailed, err)
	}
	return rm, false, nil
}

func closeIfOwned(
	rm store.PortStore,
	owned bool,
) {
	if owned {
		_ = rm.Close()
	}
}

func (b *Builder) resolveForwarding() bool {
	if b.forwarding != nil {
		return *b.forwarding
	}

	return config.GetNetbridge().Enabled
}

func (b *Builder) resolvePortRange() (int, int) {
	if b.portStart > 0 && b.portEnd > 0 {
		return b.portStart, b.portEnd
	}

	cfg := config.GetNetbridge()
	return cfg.EphemeralPortStart, cfg.EphemeralPortEnd
}
