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

// Manifold resolves arrow and quiver manifests from remote git repositories.
// Given a namespace it fetches the YAML manifest, validates and parses it,
// then validates the result with business rules.
type Manifold interface {
	// ResolveArrow fetches and validates an ArrowManifest for the given namespace.
	// The returned aggregate includes compiled OS-specific targets in manifest.Targets.
	// Also returns the raw manifest bytes and the filename it was resolved from.
	// The returned arrow carries no Namespace, except when Fletcher drafted it
	// from a ref other than the one namespace named (a branch whose release
	// assets live under a tag): then Namespace is the bare namespace at the
	// ref actually drafted, which is the revision the arrow really is.
	ResolveArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Arrow, []byte, string, error)

	// ResolveArrowAt fetches and validates an ArrowManifest at an explicit path
	// within its repository, skipping the owning-collection lookup ResolveArrow
	// performs for a quiver-hosted namespace. Use this when the caller already
	// knows the arrow's location — e.g. Follow, which just derived it from the
	// collection's own arrow list — to avoid re-resolving that same collection
	// once per local arrow.
	ResolveArrowAt(
		ctx context.Context,
		namespace domain.Namespace,
		path string,
	) (*domain.Arrow, []byte, string, error)

	// ResolveCollection fetches and validates a Quiver for the given namespace.
	ResolveCollection(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Collection, error)

	// ParseCollection translates and validates a raw quiver manifest (YAML or QUIVER.md bytes)
	// without fetching from a remote source. Derives local arrow namespaces from ns.
	ParseCollection(
		data []byte,
		ns domain.Namespace,
	) (*domain.Collection, error)

	// ParseArrow translates and validates a raw YAML arrow manifest without
	// fetching from a remote source. Returns RuleErrors if validation fails.
	ParseArrow(
		data []byte,
	) (*domain.Arrow, error)

	// ListChannels buckets every tag a namespace's repository publishes
	// into its channel. The repository's default branch is included as one
	// more pointer channel only when the repository has no tags at all —
	// not merely no ordered channels, genuinely zero tags of any kind,
	// ordered or pointer: a repository that has cut even a single
	// non-version tag already has a real channel to offer, so the moving
	// default branch is never listed alongside it. It never fails just
	// because the repository has no default branch — that only shrinks the
	// result.
	ListChannels(
		ctx context.Context,
		ns domain.Namespace,
	) ([]ChannelInfo, error)

	// Snapshot reads every tag, branch and the HEAD branch of ns's
	// repository in one round trip, cached for the manifold's cache TTL.
	Snapshot(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	// FreshSnapshot is Snapshot read live from the remote, refreshing the
	// cache: for a decision that must not act on a view up to a TTL old.
	FreshSnapshot(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	// ResolveArrowAtCommit fetches ns's manifest at commit, the commit ref
	// resolved to, and returns it stamped with ns itself. Raw-file hosts serve
	// a commit SHA as a ref; the clone path only checks out tags and branches,
	// so when the fetch at the commit fails it falls back to ref — never to
	// ns's own selector, which need not name a git ref at all — and the caller
	// verifies the commit afterwards. A manifest that fetched but is invalid
	// never falls back.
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
		rsv:       resolver.New(fetchTimeout, lookup),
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

func (m *manifold) ResolveArrowAtCommit(
	ctx context.Context,
	ns domain.Namespace,
	ref string,
	commit string,
) (*domain.Arrow, []byte, string, error) {
	arrow, raw, filename, err := m.ResolveArrow(ctx, ns.WithRef(commit))
	fallBack := ref != "" && ref != commit && !errors.Is(err, ErrInvalidManifest)
	if err != nil && fallBack {
		arrow, raw, filename, err = m.ResolveArrow(ctx, ns.WithRef(ref))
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
