package manifold

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/compiler"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/internal/parser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	resolvers "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator"
	v0 "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/versioning"
)

type stubResolver struct {
	arrowRequests   []domain.Namespace
	arrowFn         func(ns domain.Namespace) ([]byte, string, error)
	arrowData       []byte
	arrowFilename   string
	arrowErr        error
	arrowAtData     []byte
	arrowAtFilename string
	arrowAtErr      error
	arrowAtPath     string // captures the path ResolveArrowAt was called with
	quiverData      []byte
	quiverErr       error
}

func (s *stubResolver) ResolveArrow(
	_ context.Context,
	ns domain.Namespace,
) ([]byte, string, error) {
	s.arrowRequests = append(s.arrowRequests, ns)
	if s.arrowFn != nil {
		return s.arrowFn(ns)
	}
	return s.arrowData, s.arrowFilename, s.arrowErr
}

func (s *stubResolver) ResolveFoundArrow(
	ctx context.Context,
	ns domain.Namespace,
) ([]byte, string, error) {
	return s.ResolveArrow(ctx, ns)
}

func (s *stubResolver) ResolveArrowAt(
	_ context.Context,
	_ domain.Namespace,
	path string,
) ([]byte, string, error) {
	s.arrowAtPath = path
	return s.arrowAtData, s.arrowAtFilename, s.arrowAtErr
}

func (s *stubResolver) ResolveCollection(
	_ context.Context,
	_ domain.Namespace,
) ([]byte, error) {
	return s.quiverData, s.quiverErr
}

type stubTranslator struct {
	arrowErr      error
	arrow         *domain.Arrow
	precompiled   map[string]models.PrecompiledTarget
	quiverErr     error
	quiver        *domain.Collection
	quiverEntries []domain.CollectionArrowEntry
	readme        string
	readmeOK      bool
}

func (s *stubTranslator) Arrow(data []byte) (translator.Module, error) {
	if s.arrowErr != nil {
		return translator.Module{}, s.arrowErr
	}
	return translator.Module{
		Manifest:    s.arrow,
		Precompiled: s.precompiled,
		Selector:    v0.New().Selector(),
	}, nil
}

func (s *stubTranslator) Collection(data []byte) (translator.CollectionModule, error) {
	if s.quiverErr != nil {
		return translator.CollectionModule{}, s.quiverErr
	}
	var manifest domain.Collection
	if s.quiver != nil {
		manifest = *s.quiver
	}
	return translator.CollectionModule{Manifest: manifest, Entries: s.quiverEntries}, nil
}

func (s *stubTranslator) ReadSchemaInfo(data []byte) (*translator.ManifestInfo, error) {
	return nil, nil
}

func (s *stubTranslator) ExtractReadme(data []byte) (string, bool) {
	return s.readme, s.readmeOK
}

func TestNew_ReturnsManifoldInterface(t *testing.T) {
	_ = New(0, hostedBy(&stubHost{}), 0)
}

func TestNew_CustomTimeout(t *testing.T) {
	_ = New(10*time.Second, hostedBy(&stubHost{}), 0)
}

func TestNewWithClock_UsesInjectedClock(t *testing.T) {
	fixed := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, ok := NewWithClock(time.Second, nil, 0, func() time.Time { return fixed }).(*manifold); !ok {
		t.Fatal("NewWithClock(...).(*manifold) assertion failed")
	}
	crs := &stubConstraintResolver{}
	clock := &fakeClock{now: fixed}
	assertCacheExpiresAfter(t, newManifold(time.Second, nil, crs, 0, clock.Now, nil), crs, clock, defaultManifoldCacheTTL)
}

func TestNewWithResolversAndClock_UsesInjectedClock(t *testing.T) {
	fixed := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	crs := &stubConstraintResolver{}
	clock := &fakeClock{now: fixed}
	m := NewWithResolversAndClock(&stubResolver{}, crs, nil, clock.Now)
	assertCacheExpiresAfter(t, m, crs, clock, defaultManifoldCacheTTL)
}

// assertCacheExpiresAfter proves m's snapshot cache reads the injected clock
// and expires after exactly ttl.
func assertCacheExpiresAfter(
	t *testing.T,
	m Manifold,
	crs *stubConstraintResolver,
	clock *fakeClock,
	ttl time.Duration,
) {
	t.Helper()
	ns := domain.Namespace("github.com/u/r")
	start := clock.now
	if _, err := m.Snapshot(context.Background(), ns); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	clock.now = start.Add(ttl)
	if _, err := m.Snapshot(context.Background(), ns); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if crs.refsCall != 1 {
		t.Fatalf("refsCall = %d at the TTL, want 1 (still cached)", crs.refsCall)
	}
	clock.now = start.Add(ttl + time.Nanosecond)
	if _, err := m.Snapshot(context.Background(), ns); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if crs.refsCall != 2 {
		t.Errorf("refsCall = %d past the TTL, want 2 (expired)", crs.refsCall)
	}
}

// TestNew_ZeroOrNegativeCacheTTL_FallsBackToDefault proves New's own
// defensive guard: a zero or negative cacheTTL (a caller bug, or simply
// omitted) falls back to defaultManifoldCacheTTL rather than leaving the
// cache permanently expired (a zero TTL would otherwise mean "never cache
// anything," which is a much easier mistake to ship silently than to
// notice).
func TestNew_ZeroOrNegativeCacheTTL_FallsBackToDefault(t *testing.T) {
	for _, ttl := range []time.Duration{0, -time.Second} {
		if _, ok := New(time.Second, nil, ttl).(*manifold); !ok {
			t.Fatalf("New(...).(*manifold) assertion failed for ttl=%v", ttl)
		}
		crs := &stubConstraintResolver{}
		clock := &fakeClock{now: time.Now()}
		assertCacheExpiresAfter(t, newManifold(time.Second, nil, crs, ttl, clock.Now, nil), crs, clock, defaultManifoldCacheTTL)
	}
}

// TestNew_CacheTTL_ThreadsThroughAndGovernsExpiry is the fix this whole
// round is about: New's cacheTTL parameter must actually be what governs
// cache expiry, not a hardcoded constant that happens to be reachable some
// other way. Built through the constructor path New takes, with a fake
// clock and constraint resolver to avoid a real sleep, a short TTL actually
// expires a cache entry at that short duration, not at whatever the old
// hardcoded default used to be.
func TestNew_CacheTTL_ThreadsThroughAndGovernsExpiry(t *testing.T) {
	const shortTTL = 50 * time.Millisecond

	if _, ok := New(time.Second, nil, shortTTL).(*manifold); !ok {
		t.Fatal("New(...).(*manifold) assertion failed")
	}

	crs := &stubConstraintResolver{listTags: []string{"v1.0.0"}}
	now := time.Now()
	clock := &fakeClock{now: now}
	built := newManifold(time.Second, nil, crs, shortTTL, clock.Now, nil)

	ns := domain.Namespace("github.com/u/r")
	first, err := built.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(first) != 1 || first[0].Count != 1 {
		t.Fatalf("first = %+v, want a single stable channel with one member", first)
	}

	// Still within the short TTL.
	crs.listTags = []string{"v1.0.0", "v2.0.0"}
	clock.now = now.Add(shortTTL / 2)
	cached, err := built.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cached) != 1 || cached[0].Count != 1 {
		t.Fatalf("cached = %+v, want the stale-but-still-fresh single-member result", cached)
	}

	// Past the short TTL — a hardcoded 1h or 24h default would still be
	// "within TTL" here, so this specifically proves the constructor's
	// value, not some other constant, is what governs this.
	clock.now = now.Add(shortTTL + time.Millisecond)
	fresh, err := built.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fresh) != 1 || fresh[0].Count != 2 {
		t.Fatalf("fresh = %+v, want the refetched two-member result past this manifold's own short TTL", fresh)
	}
	if crs.listTagsCall != 2 {
		t.Errorf("listTagsCall = %d, want 2 (past the constructor-supplied TTL must refetch)", crs.listTagsCall)
	}
}

func TestResolveArrow_InvalidNamespace(t *testing.T) {
	namespaceErr := errors.New("invalid namespace")
	m := &manifold{
		rsv:    &stubResolver{arrowErr: namespaceErr},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	_, _, _, err := m.ResolveArrow(context.Background(), domain.Namespace("not-valid"))
	if !errors.Is(err, namespaceErr) {
		t.Fatalf("expected namespace error, got %v", err)
	}
}

func TestResolveArrow_UnsupportedPlatform(t *testing.T) {
	m := &manifold{
		rsv:    &stubResolver{arrowErr: resolver.ErrUnsupportedPlatform},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	_, _, _, err := m.ResolveArrow(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if !errors.Is(err, resolver.ErrUnsupportedPlatform) {
		t.Errorf("expected ErrUnsupportedPlatform, got %v", err)
	}
}

func TestResolveArrow_ResolverError(t *testing.T) {
	resolveErr := errors.New("resolver failed")
	m := &manifold{
		rsv:    &stubResolver{arrowErr: resolveErr},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	_, _, _, err := m.ResolveArrow(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if !errors.Is(err, resolveErr) {
		t.Errorf("expected resolveErr, got %v", err)
	}
}

func TestResolveArrow_TranslatorError(t *testing.T) {
	translateErr := errors.New("translator failed")
	m := &manifold{
		rsv:    &stubResolver{arrowData: []byte("test")},
		parser: parser.New(&stubTranslator{arrowErr: translateErr}, compiler.New(), ruleset.New()),
	}
	_, _, _, err := m.ResolveArrow(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if !errors.Is(err, translateErr) {
		t.Errorf("expected translateErr, got %v", err)
	}
	if !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("expected ErrInvalidManifest, got %v", err)
	}
}

func TestResolveArrow_Success(t *testing.T) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("install", "echo ok", false, "10s", true),
				},
				Uninstall: step.StepList{
					step.NewRunStep("uninstall", "echo bye", false, "10s", true),
				},
			},
		},
	}
	expectedManifest := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{
			Name: "my-arrow",
		},
	}
	m := &manifold{
		rsv:    &stubResolver{arrowData: []byte("test"), arrowFilename: "ARROW.md"},
		parser: parser.New(&stubTranslator{arrow: expectedManifest, precompiled: precompiled}, compiler.New(), ruleset.New()),
	}
	result, _, filename, err := m.ResolveArrow(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Name != "my-arrow" {
		t.Errorf("Name = %q, want my-arrow", result.Name)
	}
	if filename != "ARROW.md" {
		t.Errorf("filename = %q, want ARROW.md", filename)
	}
}

func TestResolveArrowAt_Success(t *testing.T) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("install", "echo ok", false, "10s", true),
				},
				Uninstall: step.StepList{
					step.NewRunStep("uninstall", "echo bye", false, "10s", true),
				},
			},
		},
	}
	expectedManifest := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{
			Name: "my-arrow",
		},
	}
	stub := &stubResolver{
		arrowAtData:     []byte("test"),
		arrowAtFilename: "tools/my-arrow.yaml",
	}
	m := &manifold{
		rsv:    stub,
		parser: parser.New(&stubTranslator{arrow: expectedManifest, precompiled: precompiled}, compiler.New(), ruleset.New()),
	}
	result, raw, filename, err := m.ResolveArrowAt(
		context.Background(),
		domain.Namespace("github.com/rabbytesoftware/quiver.essentials/my-arrow"),
		"some/path",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Name != "my-arrow" {
		t.Errorf("Name = %q, want my-arrow", result.Name)
	}
	if string(raw) != "test" {
		t.Errorf("raw = %q, want test", raw)
	}
	if filename != "tools/my-arrow.yaml" {
		t.Errorf("filename = %q, want tools/my-arrow.yaml", filename)
	}
	if stub.arrowAtPath != "some/path" {
		t.Errorf("ResolveArrowAt called with path %q, want some/path", stub.arrowAtPath)
	}
}

func TestResolveArrowAt_ResolverError(t *testing.T) {
	resolveErr := errors.New("resolver failed")
	m := &manifold{
		rsv:    &stubResolver{arrowAtErr: resolveErr},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	_, _, _, err := m.ResolveArrowAt(
		context.Background(),
		domain.Namespace("github.com/rabbytesoftware/quiver.essentials/my-arrow"),
		"some/path",
	)
	if !errors.Is(err, resolveErr) {
		t.Errorf("expected resolveErr, got %v", err)
	}
}

func TestResolveArrowAt_TranslatorError(t *testing.T) {
	translateErr := errors.New("translator failed")
	m := &manifold{
		rsv:    &stubResolver{arrowAtData: []byte("test")},
		parser: parser.New(&stubTranslator{arrowErr: translateErr}, compiler.New(), ruleset.New()),
	}
	_, _, _, err := m.ResolveArrowAt(
		context.Background(),
		domain.Namespace("github.com/rabbytesoftware/quiver.essentials/my-arrow"),
		"some/path",
	)
	if !errors.Is(err, translateErr) {
		t.Errorf("expected translateErr, got %v", err)
	}
	if !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("expected ErrInvalidManifest, got %v", err)
	}
}

func TestResolveCollection_InvalidNamespace(t *testing.T) {
	namespaceErr := errors.New("invalid namespace")
	m := &manifold{
		rsv:    &stubResolver{quiverErr: namespaceErr},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	_, err := m.ResolveCollection(context.Background(), domain.Namespace("not-valid"))
	if !errors.Is(err, namespaceErr) {
		t.Fatalf("expected namespace error, got %v", err)
	}
}

func TestResolveCollection_UnsupportedPlatform(t *testing.T) {
	m := &manifold{
		rsv:    &stubResolver{quiverErr: resolver.ErrUnsupportedPlatform},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	_, err := m.ResolveCollection(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if !errors.Is(err, resolver.ErrUnsupportedPlatform) {
		t.Errorf("expected ErrUnsupportedPlatform, got %v", err)
	}
}

func TestResolveCollection_ResolverError(t *testing.T) {
	resolveErr := errors.New("resolver failed")
	m := &manifold{
		rsv:    &stubResolver{quiverErr: resolveErr},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	_, err := m.ResolveCollection(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if !errors.Is(err, resolveErr) {
		t.Errorf("expected resolveErr, got %v", err)
	}
}

func TestResolveCollection_TranslatorError(t *testing.T) {
	translateErr := errors.New("translator failed")
	m := &manifold{
		rsv:    &stubResolver{quiverData: []byte("test")},
		parser: parser.New(&stubTranslator{quiverErr: translateErr}, compiler.New(), ruleset.New()),
	}
	_, err := m.ResolveCollection(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if !errors.Is(err, translateErr) {
		t.Errorf("expected translateErr, got %v", err)
	}
}

func TestResolveCollection_Success(t *testing.T) {
	expectedManifest := &domain.Collection{
		Meta: domain.CollectionMeta{Name: "my-quiver", Description: "A test quiver"},
	}
	m := &manifold{
		rsv: &stubResolver{quiverData: []byte("test")},
		parser: parser.New(&stubTranslator{
			quiver:        expectedManifest,
			quiverEntries: []domain.CollectionArrowEntry{{Namespace: "github.com/user/tool"}},
		}, compiler.New(), ruleset.New()),
	}
	result, err := m.ResolveCollection(
		context.Background(),
		domain.Namespace("github.com/user/repo"),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Meta.Name != "my-quiver" {
		t.Errorf("Name = %q, want my-quiver", result.Meta.Name)
	}
}

func TestResolveArrow_AssemblerValidationError(t *testing.T) {
	// ArrowManifest with duplicate variables will fail validation
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install: step.StepList{
					step.NewRunStep("Install", "install.sh", false, "", true),
				},
				Uninstall: step.StepList{
					step.NewRunStep("Uninstall", "uninstall.sh", false, "", true),
				},
			},
		},
	}
	invalidManifest := &domain.Arrow{
		Variables: []domain.Variable{
			{Name: "VAR1"},
			{Name: "VAR1"}, // duplicate
		},
	}
	m := &manifold{
		rsv:    &stubResolver{arrowData: []byte("test")},
		parser: parser.New(&stubTranslator{arrow: invalidManifest, precompiled: precompiled}, compiler.New(), ruleset.New()),
	}
	_, _, _, err := m.ResolveArrow(context.Background(), domain.Namespace("github.com/user/repo"))
	if err == nil {
		t.Fatal("expected error for invalid arrow manifest")
	}
}

func TestResolveCollection_SuccessAfterResolve(t *testing.T) {
	expectedManifest := &domain.Collection{
		Meta: domain.CollectionMeta{Name: "test-quiver", Description: "A test quiver"},
	}
	m := &manifold{
		rsv: &stubResolver{quiverData: []byte("test")},
		parser: parser.New(&stubTranslator{
			quiver:        expectedManifest,
			quiverEntries: []domain.CollectionArrowEntry{{Namespace: "github.com/user/tool"}},
		}, compiler.New(), ruleset.New()),
	}
	result, err := m.ResolveCollection(context.Background(), domain.Namespace("github.com/user/repo"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Meta.Name != "test-quiver" {
		t.Errorf("Name = %q, want test-quiver", result.Meta.Name)
	}
}

type stubConstraintResolver struct {
	branchHash   string
	branch       string
	branchErr    error
	branchCall   int
	listTags     []string
	listTagsErr  error
	listTagsCall int
	refs         *domain.RefSnapshot
	refsErr      error
	refsCall     int
}

// Refs answers from refs when set, else builds the snapshot from the
// listTags/branch fields, counting itself as both a tag and a branch lookup.
func (s *stubConstraintResolver) Refs(_ context.Context, _ domain.Namespace) (domain.RefSnapshot, error) {
	s.refsCall++
	s.listTagsCall++
	s.branchCall++
	if s.refsErr != nil {
		return domain.RefSnapshot{}, s.refsErr
	}
	if s.refs != nil {
		return *s.refs, nil
	}
	if s.listTagsErr != nil {
		return domain.RefSnapshot{}, s.listTagsErr
	}
	snap := domain.RefSnapshot{Tags: map[string]string{}, Branches: map[string]string{}}
	for _, tag := range s.listTags {
		snap.Tags[tag] = "commit-" + tag
	}
	if s.branchErr == nil && s.branch != "" {
		snap.Branches[s.branch] = s.branchHash
		snap.Head = s.branch
	}
	return snap, nil
}

type stubHost struct {
	metadata    domain.RepoMetadata
	metadataErr error
}

func (s *stubHost) RawFileURL(
	_ domain.Namespace,
	_ string,
	_ string,
) (string, error) {
	return "", errors.New("the injected resolver fetches, not the host")
}

func (s *stubHost) BlobFileURL(
	_ domain.Namespace,
	_ string,
	_ string,
) (string, error) {
	return "", nil
}

func (s *stubHost) OwnerAvatarURL(
	_ domain.Namespace,
) string {
	return ""
}

func (s *stubHost) RepoPageURL(
	_ domain.Namespace,
) string {
	return ""
}

func (s *stubHost) RepoMetadata(
	_ context.Context,
	_ domain.Namespace,
) (domain.RepoMetadata, error) {
	return s.metadata, s.metadataErr
}

func (s *stubHost) ReleaseAssets(
	_ context.Context,
	_ domain.Namespace,
	_ string,
) ([]domain.ReleaseAsset, error) {
	return nil, nil
}

func (s *stubHost) DefaultBranches() []string { return nil }

// hostedBy answers for every namespace, which is what a manifold wired to a
// host it knows looks like.
func hostedBy(h *stubHost) HostLookup {
	return func(_ domain.Namespace) (Host, bool) { return h, true }
}

func TestRepoMetadata(
	t *testing.T,
) {
	hostErr := errors.New("host refused")
	testCases := []struct {
		name    string
		hosts   HostLookup
		want    domain.RepoMetadata
		wantErr error
	}{
		{
			name:  "answered by the host of the namespace",
			hosts: hostedBy(&stubHost{metadata: domain.RepoMetadata{Stars: new(7)}}),
			want:  domain.RepoMetadata{Stars: new(7)},
		},
		{
			name:    "the host's failure is handed on",
			hosts:   hostedBy(&stubHost{metadataErr: hostErr}),
			wantErr: hostErr,
		},
		{
			name:    "no host serves it",
			hosts:   func(domain.Namespace) (Host, bool) { return nil, false },
			wantErr: ErrNoHost,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := New(time.Second, tc.hosts, time.Hour)

			got, err := m.RepoMetadata(context.Background(), "github.com/user/repo")

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestNewWithResolvers_ReturnsManifoldInterface(t *testing.T) {
	rsv := &stubResolver{}
	crs := &stubConstraintResolver{}
	_ = NewWithResolvers(rsv, crs, nil)
}

func TestNewWithResolvers_UsesInjectedResolver(t *testing.T) {
	resolveErr := errors.New("injected resolver failed")
	rsv := &stubResolver{arrowErr: resolveErr}
	crs := &stubConstraintResolver{}

	m := NewWithResolvers(rsv, crs, nil)
	_, _, _, err := m.ResolveArrow(context.Background(), domain.Namespace("github.com/user/repo"))

	if !errors.Is(err, resolveErr) {
		t.Fatalf("expected injected resolver error, got %v", err)
	}
}

// ─── ParseCollection ─────────────────────────────────────────────────────────

// ─── empty-command coverage across every lifecycle key ───────────────────────

func TestResolveArrow_QuiverHosted_ResolvesViaOwningCollection(t *testing.T) {
	precompiled := map[string]models.PrecompiledTarget{
		"*": {
			Lifecycle: domain.TargetLifecycle{
				Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "10s", true)},
				Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "10s", true)},
			},
		},
	}
	m := &manifold{
		rsv: &stubResolver{
			quiverData:      []byte("collection bytes"),
			arrowAtData:     []byte("arrow bytes"),
			arrowAtFilename: "tools/appimage-runtime.yaml",
		},
		parser: parser.New(&stubTranslator{
			quiver: &domain.Collection{
				Meta: domain.CollectionMeta{Name: "Essentials", Description: "desc"},
			},
			quiverEntries: []domain.CollectionArrowEntry{
				{Path: "tools/appimage-runtime", AUID: "appimage-runtime"},
			},
			arrow:       &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "appimage-runtime"}},
			precompiled: precompiled,
		}, compiler.New(), ruleset.New()),
	}
	ns := domain.Namespace("github.com/rabbytesoftware/quiver.essentials/appimage-runtime")
	arrow, raw, filename, err := m.ResolveArrow(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if arrow.Name != "appimage-runtime" {
		t.Errorf("Name = %q, want appimage-runtime", arrow.Name)
	}
	if string(raw) != "arrow bytes" {
		t.Errorf("raw = %q, want arrow bytes", raw)
	}
	if filename != "tools/appimage-runtime.yaml" {
		t.Errorf("filename = %q, want tools/appimage-runtime.yaml", filename)
	}
	stub := m.rsv.(*stubResolver)
	if stub.arrowAtPath != "tools/appimage-runtime" {
		t.Errorf("ResolveArrowAt called with path %q, want tools/appimage-runtime", stub.arrowAtPath)
	}
}

func TestResolveArrow_QuiverHosted_ArrowNotInCollection_ReturnsError(t *testing.T) {
	m := &manifold{
		rsv: &stubResolver{quiverData: []byte("collection bytes")},
		parser: parser.New(&stubTranslator{
			quiver: &domain.Collection{
				Meta: domain.CollectionMeta{Name: "Essentials", Description: "desc"},
			},
			quiverEntries: []domain.CollectionArrowEntry{
				{Path: "tools/other-tool"},
			},
		}, compiler.New(), ruleset.New()),
	}
	ns := domain.Namespace("github.com/rabbytesoftware/quiver.essentials/appimage-runtime")
	_, _, _, err := m.ResolveArrow(context.Background(), ns)
	if !errors.Is(err, ErrArrowNotInCollection) {
		t.Fatalf("expected ErrArrowNotInCollection, got %v", err)
	}
}

func TestResolveArrow_QuiverHosted_ExternalEntrySameNamespace_DoesNotMatch(t *testing.T) {
	m := &manifold{
		rsv: &stubResolver{quiverData: []byte("collection bytes")},
		parser: parser.New(&stubTranslator{
			quiver: &domain.Collection{
				Meta: domain.CollectionMeta{Name: "Essentials", Description: "desc"},
			},
			quiverEntries: []domain.CollectionArrowEntry{
				{Namespace: "github.com/rabbytesoftware/quiver.essentials/appimage-runtime"},
			},
		}, compiler.New(), ruleset.New()),
	}
	ns := domain.Namespace("github.com/rabbytesoftware/quiver.essentials/appimage-runtime")
	_, _, _, err := m.ResolveArrow(context.Background(), ns)
	if !errors.Is(err, ErrArrowNotInCollection) {
		t.Fatalf("expected ErrArrowNotInCollection, got %v", err)
	}
	stub := m.rsv.(*stubResolver)
	if stub.arrowAtPath != "" {
		t.Errorf("ResolveArrowAt called with path %q, want it never called", stub.arrowAtPath)
	}
}

func TestResolveArrow_QuiverHosted_CollectionResolveFails_ReturnsError(t *testing.T) {
	collErr := errors.New("network down")
	m := &manifold{
		rsv:    &stubResolver{quiverErr: collErr},
		parser: parser.New(&stubTranslator{}, compiler.New(), ruleset.New()),
	}
	ns := domain.Namespace("github.com/rabbytesoftware/quiver.essentials/appimage-runtime")
	_, _, _, err := m.ResolveArrow(context.Background(), ns)
	if !errors.Is(err, collErr) {
		t.Fatalf("expected wrapped collErr, got %v", err)
	}
}

func TestResolveArrow_NonQuiverHosted_SkipsCollectionLookup(t *testing.T) {
	m := &manifold{
		rsv: &stubResolver{arrowData: []byte("test"), arrowFilename: "ARROW.md"},
		parser: parser.New(&stubTranslator{
			arrow: &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "my-arrow"}},
			precompiled: map[string]models.PrecompiledTarget{
				"*": {
					Lifecycle: domain.TargetLifecycle{
						Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "10s", true)},
						Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "10s", true)},
					},
				},
			},
		}, compiler.New(), ruleset.New()),
	}
	_, _, filename, err := m.ResolveArrow(context.Background(), domain.Namespace("github.com/user/repo"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if filename != "ARROW.md" {
		t.Errorf("filename = %q, want ARROW.md", filename)
	}
}

// TestListChannels_BucketsTagsCorrectly_ExcludesDefaultBranchWhenTagsExist
// proves both that tag bucketing itself is correct AND that the default
// branch is never listed once the repository has any tag at all — even a
// pointer-style one like "nightly" here, with no ordered channel of its
// own. A repository's moving default branch is only ever a fallback for
// when it has nothing else to offer; live-testing against quiver.core's own
// real GitHub repo (which has both real releases and a "develop" default
// branch) caught this listing the branch alongside real channels, which is
// wrong — this test pins the fix. See TestListChannels_NoTagsAtAll_FallsBackToDefaultBranch
// for the genuinely-empty-repo case where the branch IS still included.
func TestListChannels_BucketsTagsCorrectly_ExcludesDefaultBranchWhenTagsExist(t *testing.T) {
	crs := &stubConstraintResolver{
		listTags: []string{"v1.4.0", "v1.3.0", "v1.5.0-rc1", "v1.5.0-rc2", "nightly"},
		branch:   "main",
	}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	got, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/r"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byName := make(map[string]ChannelInfo)
	for _, c := range got {
		byName[c.Name] = c
	}

	stable, ok := byName["stable"]
	if !ok {
		t.Fatal("missing stable channel")
	}
	if stable.Kind != "ordered" || stable.Latest != "v1.4.0" || stable.Count != 2 {
		t.Errorf("stable = %+v, want kind=ordered latest=v1.4.0 count=2", stable)
	}

	rc, ok := byName["rc"]
	if !ok {
		t.Fatal("missing rc channel")
	}
	if rc.Kind != "ordered" || rc.Latest != "v1.5.0-rc2" || rc.Count != 2 {
		t.Errorf("rc = %+v, want kind=ordered latest=v1.5.0-rc2 count=2", rc)
	}
	if got, want := rc.Members, []string{"v1.5.0-rc2", "v1.5.0-rc1"}; !slices.Equal(got, want) {
		t.Errorf("rc.Members = %v, want %v", got, want)
	}

	nightlyTag, ok := byName["nightly"]
	if !ok {
		t.Fatal("missing nightly pointer channel from the tag")
	}
	if nightlyTag.Kind != "pointer" || nightlyTag.Latest != "nightly" {
		t.Errorf("nightly tag channel = %+v, want kind=pointer latest=nightly", nightlyTag)
	}

	if _, ok := byName["main"]; ok {
		t.Error("default branch \"main\" must not be listed: the repository already has tags (nightly, plus real releases)")
	}

	if len(got) == 0 || got[0].Name != StableChannel {
		t.Errorf("got[0].Name = %q, want stable first", got[0].Name)
	}
}

// TestListChannels_NoTagsAtAll_FallsBackToDefaultBranch is the genuine
// fallback case: a repository with zero tags of any kind has nothing else
// to offer, so its default branch is listed as the sole pointer channel.
func TestListChannels_NoTagsAtAll_FallsBackToDefaultBranch(t *testing.T) {
	crs := &stubConstraintResolver{
		listTags: nil,
		branch:   "develop",
	}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	got, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/r"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want 1 (just the default branch), got %+v", len(got), got)
	}
	if got[0].Name != "develop" || got[0].Kind != "pointer" || got[0].Latest != "develop" {
		t.Errorf("got[0] = %+v, want the default branch as the sole pointer channel", got[0])
	}
}

func TestListChannels_RealWorldPrefixStyleConvention(t *testing.T) {
	// quiver.core's own actual, live GitHub tags — the exact set that
	// exposed this bug in a real smoke test against the real repo. Do not
	// simplify this fixture back to synthetic suffix-style tags.
	crs := &stubConstraintResolver{
		listTags: []string{
			"stable-26.5.1", "stable-26.5",
			"beta-26.5", "beta-26.5-1", "beta-26.5-2", "beta-26.5-3", "beta-26.5-4",
			"nightly-latest",
		},
	}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	got, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/r"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// This fixture stubs no default branch (stubConstraintResolver.branch is
	// the zero value ""), so DefaultBranch returns ("", "", nil) and
	// ListChannels's branch != "" guard skips adding a branch pointer
	// channel. Total is exactly 3: the "stable" and "beta" ordered channels,
	// plus "nightly-latest" as the one leftover pointer tag.
	if len(got) != 3 {
		t.Fatalf("len(got) = %d, want 3 (stable, beta, nightly-latest) — got %+v", len(got), got)
	}

	byName := make(map[string]ChannelInfo)
	for _, c := range got {
		byName[c.Name] = c
	}

	stable, ok := byName["stable"]
	if !ok {
		t.Fatal("missing stable channel")
	}
	if stable.Count != 2 {
		t.Errorf("stable.Count = %d, want 2 (beta-26.5 must NOT be counted as stable)", stable.Count)
	}
	for _, m := range stable.Members {
		if m == "beta-26.5" {
			t.Errorf("stable.Members contains beta-26.5, want it excluded")
		}
	}

	beta, ok := byName["beta"]
	if !ok {
		t.Fatal("missing beta channel — the 5 beta-26.5* tags must group into one channel, not fragment into singleton pointer channels")
	}
	if beta.Count != 5 {
		t.Errorf("beta.Count = %d, want 5", beta.Count)
	}

	// A tag consumed as a member of an ordered channel must never ALSO
	// appear as its own standalone pointer channel — that would duplicate
	// it in the result under two different Names.
	for _, dup := range []string{"beta-26.5-1", "beta-26.5-2", "beta-26.5-3", "beta-26.5-4"} {
		if _, ok := byName[dup]; ok {
			t.Errorf("byName[%q] exists as a standalone pointer channel, want it absent (already counted inside beta.Members)", dup)
		}
	}
}

// TestListChannels_DeterministicOrderAcrossRepeatedCalls guards against Go's
// randomized map iteration leaking into ListChannels's result order.
// ListChannels used to build its result by ranging over an internal
// map[string][]string bucket, so the returned slice's order was empirically
// observed to differ across otherwise-identical calls -- a real bug, since
// this endpoint exists specifically to back a UI dropdown that needs stable
// ordering. Map iteration randomization is probabilistic, not guaranteed on
// any single run, so this calls ListChannels many times on the same input
// and requires every result to match the first one exactly, in order.
func TestListChannels_DeterministicOrderAcrossRepeatedCalls(t *testing.T) {
	crs := &stubConstraintResolver{
		listTags: []string{"v1.4.0", "v1.3.0", "v1.5.0-rc1", "v1.5.0-rc2", "nightly"},
		branch:   "main",
	}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	const runs = 20
	var first []ChannelInfo
	for i := 0; i < runs; i++ {
		got, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/r"))
		if err != nil {
			t.Fatalf("run %d: unexpected error: %v", i, err)
		}
		if i == 0 {
			first = got
			if len(first) == 0 || first[0].Name != StableChannel {
				t.Fatalf("run %d: stable must be first, got %+v", i, first)
			}
			continue
		}
		if !reflect.DeepEqual(first, got) {
			t.Fatalf("run %d: order differs from run 0\nrun 0: %+v\nrun %d: %+v", i, first, i, got)
		}
	}
}

func TestListChannels_NoDefaultBranch_StillReturnsTagChannels(t *testing.T) {
	crs := &stubConstraintResolver{
		listTags:  []string{"v1.0.0"},
		branchErr: errors.New("no HEAD symref"),
	}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	got, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/r"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Name != "stable" {
		t.Errorf("got %+v, want exactly one stable channel", got)
	}
}

func TestListChannels_ListTagsError_Propagates(t *testing.T) {
	listErr := errors.New("dial tcp: connection refused")
	crs := &stubConstraintResolver{listTagsErr: listErr}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	_, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/r"))
	if !errors.Is(err, listErr) {
		t.Fatalf("err = %v, want wrapping %v", err, listErr)
	}
}

// TestListChannels_ListTagsError_NotCached proves a failed lookup is never
// cached: a second call, even with the same failing resolver, must still
// attempt ListTags again rather than silently reusing an error result (in
// this case there is nothing to reuse, but the important thing is that
// ListTags is still called).
func TestListChannels_ListTagsError_NotCached(t *testing.T) {
	listErr := errors.New("dial tcp: connection refused")
	crs := &stubConstraintResolver{listTagsErr: listErr}
	m := NewWithResolvers(&stubResolver{}, crs, nil)
	ns := domain.Namespace("github.com/u/r")

	_, err1 := m.ListChannels(context.Background(), ns)
	_, err2 := m.ListChannels(context.Background(), ns)

	if !errors.Is(err1, listErr) || !errors.Is(err2, listErr) {
		t.Fatalf("expected both calls to fail with %v, got %v and %v", listErr, err1, err2)
	}
	if crs.listTagsCall != 2 {
		t.Errorf("listTagsCall = %d, want 2 (an error must never be cached)", crs.listTagsCall)
	}
}

// TestListChannels_SecondCall_ServedFromCache is the actual regression
// guard for the "ListChannels hit twice or more per page view" report: a
// second call for the same namespace must not touch ListTags or
// DefaultBranch again, and must return the same result.
func TestListChannels_SecondCall_ServedFromCache(t *testing.T) {
	// No tags at all, so the default-branch fallback is exercised too (per
	// the "exclude default branch once any tag exists" fix, DefaultBranch
	// is skipped whenever listTags is non-empty) — this way both
	// call-count assertions below are meaningful.
	crs := &stubConstraintResolver{
		listTags: nil,
		branch:   "main",
	}
	m := NewWithResolvers(&stubResolver{}, crs, nil)
	ns := domain.Namespace("github.com/u/r")

	first, err := m.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	second, err := m.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("second call = %+v, want identical to first %+v", second, first)
	}
	if crs.listTagsCall != 1 {
		t.Errorf("listTagsCall = %d, want 1 (second call must be served from cache)", crs.listTagsCall)
	}
	if crs.branchCall != 1 {
		t.Errorf("branchCall = %d, want 1 (second call must be served from cache)", crs.branchCall)
	}
}

// TestListChannels_DifferentNamespaces_CachedIndependently proves the cache
// is keyed per namespace, not a single global slot.
func TestListChannels_DifferentNamespaces_CachedIndependently(t *testing.T) {
	crs := &stubConstraintResolver{listTags: []string{"v1.0.0"}}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	if _, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/one")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/two")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if crs.listTagsCall != 2 {
		t.Errorf("listTagsCall = %d, want 2 (one live call per distinct namespace)", crs.listTagsCall)
	}
}

func TestListChannels_AreTheSnapshotsChannels(t *testing.T) {
	snap := domain.RefSnapshot{
		Tags:     map[string]string{"v1.0.0": "c100", "v2.0.0": "c200", "v3.0.0-rc1": "c3rc"},
		Branches: map[string]string{"main": "cmain"},
		Head:     "main",
	}
	boom := errors.New("ls-remote failed")

	testCases := []struct {
		name    string
		snap    domain.RefSnapshot
		snapErr error
	}{
		{name: "tagged repository", snap: snap},
		{
			name: "no stable release",
			snap: domain.RefSnapshot{Tags: map[string]string{"v3.0.0-rc1": "c3rc"}, Branches: map[string]string{"main": "cmain"}, Head: "main"},
		},
		{name: "no head branch", snap: domain.RefSnapshot{Tags: map[string]string{"v1.0.0": "c100"}}},
		{name: "unreachable remote", snapErr: boom},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := NewWithResolvers(&stubResolver{}, &stubConstraintResolver{refs: &tc.snap, refsErr: tc.snapErr}, nil).(*manifold)
			require.True(t, ok)
			ns := domain.Namespace("github.com/acme/tool")

			channels, err := m.ListChannels(context.Background(), ns)
			if tc.snapErr != nil {
				require.ErrorIs(t, err, tc.snapErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, ChannelsOf(tc.snap), channels)
		})
	}
}

func TestListChannels_SnapshotError_Propagates(t *testing.T) {
	refsErr := errors.New("dial tcp: connection refused")
	crs := &stubConstraintResolver{refsErr: refsErr}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	_, err := m.ListChannels(context.Background(), domain.Namespace("github.com/u/r"))
	if !errors.Is(err, refsErr) {
		t.Errorf("err = %v, want %v", err, refsErr)
	}
}

// TestListChannels_CacheExpiresAfterTTL_RefetchesLive proves the cache
// eventually re-checks the remote: past its TTL, a third call must hit
// ListTags again, and must pick up a tag added in the meantime.
func TestListChannels_CacheExpiresAfterTTL_RefetchesLive(t *testing.T) {
	const testTTL = 24 * time.Hour
	crs := &stubConstraintResolver{listTags: []string{"v1.0.0"}}
	now := time.Now()
	clock := &fakeClock{now: now}
	m := &manifold{
		parser:    parser.New(translator.NewTranslator(), compiler.New(), ruleset.New()),
		snapshots: versioning.New(crs, clock.Now, testTTL),
	}
	ns := domain.Namespace("github.com/u/r")

	first, err := m.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(first) != 1 || first[0].Latest != "v1.0.0" {
		t.Fatalf("first = %+v, want a single stable channel at v1.0.0", first)
	}

	// Still within TTL: served from cache, unaffected by the new tag.
	crs.listTags = []string{"v1.0.0", "v2.0.0"}
	clock.now = now.Add(time.Hour)
	cached, err := m.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cached) != 1 || cached[0].Latest != "v1.0.0" {
		t.Fatalf("cached = %+v, want the stale-but-still-fresh v1.0.0 result", cached)
	}
	if crs.listTagsCall != 1 {
		t.Errorf("listTagsCall = %d, want 1 (still within TTL)", crs.listTagsCall)
	}

	// Past TTL: must refetch and pick up the new tag.
	clock.now = now.Add(testTTL + time.Minute)
	fresh, err := m.ListChannels(context.Background(), ns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fresh) != 1 || fresh[0].Latest != "v2.0.0" {
		t.Fatalf("fresh = %+v, want the refetched v2.0.0 result", fresh)
	}
	if crs.listTagsCall != 2 {
		t.Errorf("listTagsCall = %d, want 2 (past TTL must refetch)", crs.listTagsCall)
	}
}

// fakeClock lets a test move a manifold's clock forward deterministically,
// to test cache-TTL expiry without a real sleep.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func commitManifold(
	rsv *stubResolver,
	trs *stubTranslator,
) *manifold {
	if trs == nil {
		trs = &stubTranslator{
			arrow: &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "my-arrow"}},
			precompiled: map[string]models.PrecompiledTarget{
				"*": {
					Lifecycle: domain.TargetLifecycle{
						Install:   step.StepList{step.NewRunStep("install", "echo ok", false, "10s", true)},
						Uninstall: step.StepList{step.NewRunStep("uninstall", "echo bye", false, "10s", true)},
					},
				},
			},
		}
	}
	return &manifold{rsv: rsv, parser: parser.New(trs, compiler.New(), ruleset.New())}
}

func TestResolveArrowAtCommit_FetchesAtTheCommitAndStampsTheOriginalNamespace(t *testing.T) {
	const commit = "9dd0b183177a64ec71a2672d1cd7cf0c70bb4877"
	rsv := &stubResolver{arrowData: []byte("test"), arrowFilename: "ARROW.md"}
	m := commitManifold(rsv, nil)
	ns := domain.Namespace("github.com/u/r@stable")

	arrow, raw, filename, err := m.ResolveArrowAtCommit(context.Background(), ns, "v1.2.0", commit)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []domain.Namespace{ns.WithRef(commit)}; !slices.Equal(rsv.arrowRequests, want) {
		t.Errorf("requests = %v, want %v", rsv.arrowRequests, want)
	}
	if arrow.Namespace != ns {
		t.Errorf("Namespace = %q, want %q", arrow.Namespace, ns)
	}
	if string(raw) != "test" || filename != "ARROW.md" {
		t.Errorf("raw = %q, filename = %q", raw, filename)
	}
}

// A clone-only host serves no SHA, and a selector that is not itself a git
// ref names nothing there: the fallback must fetch the resolved ref.
func TestResolveArrowAtCommit_CommitRefused_FallsBackToTheResolvedRef(t *testing.T) {
	const commit = "9dd0b18"
	testCases := []struct {
		name string
		ns   domain.Namespace
		ref  string
	}{
		{name: "channel", ns: "git.example.org/u/r@stable", ref: "stable-26.6.0"},
		{name: "constraint", ns: "git.example.org/u/r@v1.*", ref: "v1.3.0"},
		{name: "pointer tag", ns: "git.example.org/u/r@nightly", ref: "nightly"},
		{name: "refless identity", ns: "git.example.org/u/r", ref: "v2.0.0"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rsv := &stubResolver{arrowFn: func(requested domain.Namespace) ([]byte, string, error) {
				if requested.Ref() != tc.ref {
					return nil, "", resolvers.ErrFetchFailed
				}
				return []byte("test"), "ARROW.md", nil
			}}
			m := commitManifold(rsv, nil)

			arrow, raw, _, err := m.ResolveArrowAtCommit(context.Background(), tc.ns, tc.ref, commit)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := []domain.Namespace{tc.ns.WithRef(commit), tc.ns.WithRef(tc.ref)}
			if !slices.Equal(rsv.arrowRequests, want) {
				t.Errorf("requests = %v, want %v", rsv.arrowRequests, want)
			}
			if arrow.Namespace != tc.ns {
				t.Errorf("Namespace = %q, want %q", arrow.Namespace, tc.ns)
			}
			if string(raw) != "test" {
				t.Errorf("raw = %q", raw)
			}
		})
	}
}

func TestResolveArrowAtCommit_NoSeparateRefToFallBackTo_FetchesOnce(t *testing.T) {
	const commit = "9dd0b18"
	testCases := []struct {
		name string
		ref  string
	}{
		{name: "no resolved ref", ref: ""},
		{name: "the resolved ref is the commit", ref: commit},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rsv := &stubResolver{arrowErr: resolvers.ErrFetchFailed}
			m := commitManifold(rsv, nil)
			ns := domain.Namespace("git.example.org/u/r@" + commit)

			_, _, _, err := m.ResolveArrowAtCommit(context.Background(), ns, tc.ref, commit)
			if !errors.Is(err, resolvers.ErrFetchFailed) {
				t.Fatalf("err = %v, want ErrFetchFailed", err)
			}
			if want := []domain.Namespace{ns.WithRef(commit)}; !slices.Equal(rsv.arrowRequests, want) {
				t.Errorf("requests = %v, want %v", rsv.arrowRequests, want)
			}
		})
	}
}

func TestResolveArrowAtCommit_WhatTheRefCannotChange_IsAskedOnce(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
	}{
		{name: "the repository is too large", err: resolver.ErrRepositoryTooLarge},
		{name: "the manifest is too large", err: resolver.ErrManifestTooLarge},
		{name: "the host asks to wait", err: &resolver.HostBusyError{RetryAfter: time.Minute}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			const commit = "9dd0b18"
			ns := domain.Namespace("git.example.org/u/r@stable")
			rsv := &stubResolver{arrowErr: tc.err}

			_, _, _, err := commitManifold(rsv, nil).ResolveArrowAtCommit(context.Background(), ns, "v1.0.0", commit)

			if !errors.Is(err, tc.err) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
			if want := []domain.Namespace{ns.WithRef(commit)}; !slices.Equal(rsv.arrowRequests, want) {
				t.Errorf("requests = %v, want %v", rsv.arrowRequests, want)
			}
		})
	}
}

func TestResolveArrowAtCommit_BothFetchesFail_ReturnsTheError(t *testing.T) {
	rsv := &stubResolver{arrowErr: resolvers.ErrNotFound}
	m := commitManifold(rsv, nil)
	ns := domain.Namespace("github.com/u/r@stable")

	_, _, _, err := m.ResolveArrowAtCommit(context.Background(), ns, "v1.0.0", "9dd0b18")
	if !errors.Is(err, resolvers.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if want := []domain.Namespace{ns.WithRef("9dd0b18"), ns.WithRef("v1.0.0")}; !slices.Equal(rsv.arrowRequests, want) {
		t.Errorf("requests = %v, want the commit then the resolved ref", rsv.arrowRequests)
	}
}

func TestResolveArrowAtCommit_InvalidManifestAtCommit_DoesNotFallBack(t *testing.T) {
	rsv := &stubResolver{arrowData: []byte("test"), arrowFilename: "ARROW.md"}
	m := commitManifold(rsv, &stubTranslator{arrowErr: errors.New("bad yaml")})

	_, _, _, err := m.ResolveArrowAtCommit(context.Background(), domain.Namespace("github.com/u/r@v1.0.0"), "v1.0.0", "9dd0b18")
	if !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("err = %v, want ErrInvalidManifest", err)
	}
	if len(rsv.arrowRequests) != 1 {
		t.Errorf("requests = %v, want only the commit", rsv.arrowRequests)
	}
}

func TestFreshSnapshot_DelegatesToVersioning(t *testing.T) {
	snap := domain.RefSnapshot{Tags: map[string]string{"v1.0.0": "c100"}}
	crs := &stubConstraintResolver{refs: &snap}
	m := NewWithResolvers(&stubResolver{}, crs, nil)

	for range 2 {
		got, err := m.FreshSnapshot(context.Background(), domain.Namespace("github.com/u/r"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got, snap) {
			t.Fatalf("FreshSnapshot = %+v, want %+v", got, snap)
		}
	}
	if crs.refsCall != 2 {
		t.Errorf("refsCall = %d, want 2 (every fresh read goes live)", crs.refsCall)
	}
}

func TestVersioningReExports_Delegate(t *testing.T) {
	snap := domain.RefSnapshot{Tags: map[string]string{"v1.0.0": "c100", "v1.1.0": "c110"}}
	resolved := domain.Resolved{Ref: "v1.0.0", Commit: "c100"}
	kind := domain.SelectorOrderedChannel

	gotKind, gotErr := ClassifySelector("stable", snap)
	wantKind, wantErr := versioning.ClassifySelector("stable", snap)
	assertSame(t, "ClassifySelector", []any{gotKind, gotErr}, []any{wantKind, wantErr})

	gotChannel, gotErr := DefaultChannel(snap)
	wantChannel, wantErr := versioning.DefaultChannel(snap)
	assertSame(t, "DefaultChannel", []any{gotChannel, gotErr}, []any{wantChannel, wantErr})

	gotCommit, gotOK := RefCommit(kind, "stable", "v1.0.0", snap)
	wantCommit, wantOK := versioning.RefCommit(kind, "stable", "v1.0.0", snap)
	assertSame(t, "RefCommit", []any{gotCommit, gotOK}, []any{wantCommit, wantOK})

	assertSame(t, "HasEmptyComponent", []any{HasEmptyComponent("a//b")}, []any{versioning.HasEmptyComponent("a//b")})

	gotTarget, gotErr := Target(kind, "stable", snap)
	wantTarget, wantErr := versioning.Target(kind, "stable", snap)
	assertSame(t, "Target", []any{gotTarget, gotErr}, []any{wantTarget, wantErr})

	gotTarget, gotOutdated, gotErr := Drift(kind, "stable", resolved, snap)
	wantTarget, wantOutdated, wantErr := versioning.Drift(kind, "stable", resolved, snap)
	assertSame(t, "Drift", []any{gotTarget, gotOutdated, gotErr}, []any{wantTarget, wantOutdated, wantErr})

	gotTarget, gotErr = Admit(kind, "stable", "v1.0.0", snap)
	wantTarget, wantErr = versioning.Admit(kind, "stable", "v1.0.0", snap)
	assertSame(t, "Admit", []any{gotTarget, gotErr}, []any{wantTarget, wantErr})
}

func assertSame(
	t *testing.T,
	name string,
	got []any,
	want []any,
) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}
