package manifold

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/compiler"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/internal/parser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	resolvers "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/versioning"
)

type Manifold interface {
	ResolveArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Arrow, []byte, string, error)

	ResolveFoundArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Arrow, []byte, string, error)

	ResolveArrowAt(
		ctx context.Context,
		namespace domain.Namespace,
		path string,
	) (*domain.Arrow, []byte, string, error)

	ResolveCollection(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Collection, error)

	ParseCollection(
		data []byte,
		ns domain.Namespace,
	) (*domain.Collection, error)

	ParseArrow(
		data []byte,
	) (*domain.Arrow, error)

	ListChannels(
		ctx context.Context,
		ns domain.Namespace,
	) ([]ChannelInfo, error)

	Snapshot(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	FreshSnapshot(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	ResolveArrowAtCommit(
		ctx context.Context,
		ns domain.Namespace,
		ref string,
		commit string,
	) (*domain.Arrow, []byte, string, error)

	RepoMetadata(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RepoMetadata, error)
}

// StableChannel is the channel a tag belongs to when it carries no channel
// suffix at all.
const StableChannel = resolvers.StableChannel

// ChannelInfo describes one channel a namespace's repository publishes.
type ChannelInfo = models.ChannelInfo

// defaultManifoldCacheTTL is the fallback used when a Manifold is built with
// no explicit cache TTL (a zero/negative value passed to New, or
// NewWithResolvers's own test/harness construction path). It must equal
// internal/app/repositories/arrow/internal/store/store.go's own
// defaultVersionCheckTTL: production wiring (internal/engine/container.go)
// ties the real cache TTL to the SAME config.GetArrows().VersionCheckTTL
// value that store.go's drift-check throttle already reads, specifically so
// the two can never silently drift apart — an hour-scale "is this arrow due
// for a recheck" throttle and a cache with a longer staleness window would
// otherwise let a cache hit silently swallow a check the throttle just said
// was due. This constant is only the shared fallback both layers already
// agree on when config supplies nothing usable; it is not itself the
// mechanism that keeps them in sync — the shared config value is.
const defaultManifoldCacheTTL = time.Hour

type manifold struct {
	rsv       resolver.Resolver
	parser    parser.Parser
	hosts     HostLookup
	timeout   time.Duration
	fl        fletcher.Fletcher
	snapshots versioning.Snapshots
}

// New builds a Manifold that asks lookup whatever only a git host can answer.
// A nil lookup is a manifold that knows no hosts, which resolves every
// namespace by cloning it. cacheTTL bounds the Snapshot/ListChannels cache; a zero or negative value falls back to defaultManifoldCacheTTL.
// Callers should derive cacheTTL from config.GetArrows().VersionCheckTTL
// (see internal/engine/container.go) so this cache's staleness window can
// never outlive the drift-check throttle that value already governs.
func New(
	fetchTimeout time.Duration,
	lookup HostLookup,
	cacheTTL time.Duration,
	opts ...Option,
) Manifold {
	return newManifold(fetchTimeout, lookup, resolvers.NewConstraintResolver(fetchTimeout), cacheTTL, time.Now, opts)
}

// NewWithClock is New with an injectable clock, so a test can advance time
// deterministically past cacheTTL — including the real, config-derived
// production default — without a real sleep. Its one caller today is the
// integration test harness (tests/kit); production wiring always uses New.
func NewWithClock(
	fetchTimeout time.Duration,
	lookup HostLookup,
	cacheTTL time.Duration,
	clock func() time.Time,
	opts ...Option,
) Manifold {
	return newManifold(fetchTimeout, lookup, resolvers.NewConstraintResolver(fetchTimeout), cacheTTL, clock, opts)
}

func newManifold(
	fetchTimeout time.Duration,
	lookup HostLookup,
	crs resolvers.ConstraintResolver,
	cacheTTL time.Duration,
	clock func() time.Time,
	opts []Option,
) Manifold {
	lookup = hosts.Or(lookup)
	if cacheTTL <= 0 {
		cacheTTL = defaultManifoldCacheTTL
	}

	return withOptions(&manifold{
		rsv:       resolver.New(fetchTimeout, lookup, ""),
		parser:    parser.New(translator.NewTranslator(), compiler.New(), ruleset.New()),
		hosts:     lookup,
		timeout:   fetchTimeout,
		snapshots: versioning.New(crs, clock, cacheTTL),
	}, opts)
}

// NewWithResolvers builds a Manifold with an injected resolver, constraint
// resolver and host lookup. Intended for tests that need to control how
// namespaces are resolved; its cache TTL is always defaultManifoldCacheTTL,
// with the real clock, since no caller of this constructor previously
// needed either different — see NewWithResolversAndClock for the one that
// does.
func NewWithResolvers(
	rsv resolver.Resolver,
	crs resolvers.ConstraintResolver,
	lookup HostLookup,
	opts ...Option,
) Manifold {
	return NewWithResolversAndClock(rsv, crs, lookup, time.Now, opts...)
}

func NewWithResolversAndClock(
	rsv resolver.Resolver,
	crs resolvers.ConstraintResolver,
	lookup HostLookup,
	clock func() time.Time,
	opts ...Option,
) Manifold {
	return withOptions(&manifold{
		rsv:       rsv,
		parser:    parser.New(translator.NewTranslator(), compiler.New(), ruleset.New()),
		hosts:     hosts.Or(lookup),
		snapshots: versioning.New(crs, clock, defaultManifoldCacheTTL),
	}, opts)
}

func withOptions(
	m *manifold,
	opts []Option,
) Manifold {
	for _, opt := range opts {
		opt(m)
	}
	return m
}

func (m *manifold) ResolveArrow(
	ctx context.Context,
	namespace domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	raw, filename, err := m.resolveArrowBytes(ctx, namespace)
	return m.arrowFrom(ctx, namespace, raw, filename, err)
}

func (m *manifold) ResolveFoundArrow(
	ctx context.Context,
	namespace domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	rawFilesOnly := &manifold{rsv: m.rsv.RawFilesOnly(), parser: m.parser}
	raw, filename, err := rawFilesOnly.resolveArrowBytes(ctx, namespace)
	return m.arrowFrom(ctx, namespace, raw, filename, err)
}

func (m *manifold) arrowFrom(
	ctx context.Context,
	namespace domain.Namespace,
	raw []byte,
	filename string,
	err error,
) (*domain.Arrow, []byte, string, error) {
	draftedFrom := ""
	if err != nil && m.fl != nil {
		raw, filename, draftedFrom, err = m.fl.Recover(ctx, namespace, err)
	}
	if err != nil {
		return nil, nil, "", err
	}

	arrow, err := m.ParseArrow(raw)
	if err != nil {
		return nil, nil, "", err
	}
	if draftedFrom != "" {
		arrow.Namespace = namespace.WithRef(draftedFrom)
	}

	return arrow, raw, filename, nil
}

func (m *manifold) ResolveArrowAt(
	ctx context.Context,
	namespace domain.Namespace,
	path string,
) (*domain.Arrow, []byte, string, error) {
	raw, filename, err := m.rsv.ResolveArrowAt(ctx, namespace, path)
	if err != nil {
		return nil, nil, "", err
	}

	arrow, err := m.ParseArrow(raw)
	if err != nil {
		return nil, nil, "", err
	}

	return arrow, raw, filename, nil
}

// resolveArrowBytes fetches an arrow manifest's raw bytes. A quiver-hosted
// (4-segment) namespace has no fixed on-disk location: its file can live
// anywhere in its owning collection's repository, so the owning collection
// is resolved first and its AUID looked up there. Every other namespace
// keeps the flat ARROW.md/arrow.yaml-at-root lookup.
func (m *manifold) resolveArrowBytes(
	ctx context.Context,
	namespace domain.Namespace,
) ([]byte, string, error) {
	if !namespace.BareNamespace().IsQuiverHosted() {
		return m.rsv.ResolveArrow(ctx, namespace)
	}

	path, err := m.resolveLocalArrowPath(ctx, namespace)
	if err != nil {
		return nil, "", err
	}
	return m.rsv.ResolveArrowAt(ctx, namespace, path)
}

func (m *manifold) resolveLocalArrowPath(
	ctx context.Context,
	namespace domain.Namespace,
) (string, error) {
	bare := namespace.BareNamespace()
	quid := domain.Namespace(bare.GetQUID()).WithRef(namespace.Ref())

	coll, err := m.ResolveCollection(ctx, quid)
	if err != nil {
		return "", fmt.Errorf("manifold: resolve owning collection %s for arrow %s: %w", quid, namespace, err)
	}

	for _, a := range coll.Arrows {
		if a.IsLocal && a.Namespace.BareNamespace() == bare {
			return a.SourcePath, nil
		}
	}

	return "", fmt.Errorf("manifold: arrow %s: %w", namespace, ErrArrowNotInCollection)
}

func (m *manifold) ParseArrow(
	data []byte,
) (*domain.Arrow, error) {
	return m.parser.Arrow(data)
}

func (m *manifold) ParseCollection(
	data []byte,
	ns domain.Namespace,
) (*domain.Collection, error) {
	return m.parser.Collection(data, ns)
}

func (m *manifold) ListChannels(
	ctx context.Context,
	ns domain.Namespace,
) ([]ChannelInfo, error) {
	snap, err := m.Snapshot(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("manifold: list channels: %w", err)
	}
	return versioning.ChannelsOf(snap), nil
}

func (m *manifold) Snapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	return m.snapshots.Snapshot(ctx, ns)
}

func (m *manifold) FreshSnapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	return m.snapshots.FreshSnapshot(ctx, ns)
}

func isFinal(
	err error,
) bool {
	var busy *resolver.HostBusyError
	tooLarge := errors.Is(err, resolver.ErrRepositoryTooLarge) || errors.Is(err, resolver.ErrManifestTooLarge)
	return tooLarge || errors.Is(err, ErrInvalidManifest) || errors.As(err, &busy)
}

func (m *manifold) ResolveArrowAtCommit(
	ctx context.Context,
	ns domain.Namespace,
	ref string,
	commit string,
) (*domain.Arrow, []byte, string, error) {
	return arrowAtCommit(ctx, ns, ref, commit, m.ResolveArrow)
}

func arrowAtCommit(
	ctx context.Context,
	ns domain.Namespace,
	ref string,
	commit string,
	resolve func(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Arrow, []byte, string, error),
) (*domain.Arrow, []byte, string, error) {
	arrow, raw, filename, err := resolve(ctx, ns.WithRef(commit))
	if err != nil && ref != "" && ref != commit && !isFinal(err) {
		arrow, raw, filename, err = resolve(ctx, ns.WithRef(ref))
	}
	if err != nil {
		return nil, nil, "", fmt.Errorf("manifold: resolve arrow %s at %s (commit %s): %w", ns, ref, commit, err)
	}
	if DraftedElsewhere(arrow, ref) {
		return nil, nil, "", fmt.Errorf("manifold: resolve arrow %s at %s (commit %s): %w", ns, ref, commit, NotARelease(arrow))
	}

	arrow.Namespace = ns
	return arrow, raw, filename, nil
}

func (m *manifold) ResolveCollection(
	ctx context.Context,
	namespace domain.Namespace,
) (*domain.Collection, error) {
	data, err := m.rsv.ResolveCollection(ctx, namespace)
	if err != nil {
		return nil, err
	}
	return m.ParseCollection(data, namespace)
}

func (m *manifold) RepoMetadata(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RepoMetadata, error) {
	host, ok := m.hosts(ns)
	if !ok {
		return domain.RepoMetadata{}, fmt.Errorf("manifold: repo metadata %s: %w", ns, ErrNoHost)
	}
	return host.RepoMetadata(ctx, ns)
}
