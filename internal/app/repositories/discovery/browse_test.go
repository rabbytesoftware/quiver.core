package discovery_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func browseSource(host string) discovery.BrowseSource {
	return discovery.BrowseSource{Host: host, Sort: "stars", MinStars: 500, PushedWithin: 24 * time.Hour, Limit: 10}
}

func withMaxStars(
	source discovery.BrowseSource,
	maxStars int,
) discovery.BrowseSource {
	source.MaxStars = maxStars
	return source
}

func oneAtATime(c *discovery.Config) {
	c.FetchConcurrency = 1
}

func absentFor(
	absent ...string,
) func(context.Context, domain.Namespace) (*domain.Arrow, []byte, string, error) {
	ok := resolvesTo("X")
	return func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, []byte, string, error) {
		for _, name := range absent {
			if ns.BareNamespace() == domain.Namespace("github.com/acme/"+name) {
				return notFound(ctx, ns)
			}
		}
		return ok(ctx, ns)
	}
}

func browseProvider(names ...string) *stubProvider {
	candidates := make([]provider.Candidate, 0, len(names))
	for _, name := range names {
		candidates = append(candidates, candidate("github.com/acme/"+name, "main"))
	}
	return &stubProvider{host: "github.com", unmarkedCandidates: candidates}
}

func parsesTo(name string) func([]byte) (*domain.Arrow, error) {
	return func([]byte) (*domain.Arrow, error) {
		return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: name}}, nil
	}
}

func notFound(context.Context, domain.Namespace) (*domain.Arrow, []byte, string, error) {
	return nil, nil, "", fmt.Errorf("fletcher: %w", manifoldresolver.ErrManifestNotFound)
}

func TestBrowse_NoSources_ReturnsError(t *testing.T) {
	d := newDiscovery(t, nil, &stubManifold{}, newVault(t), neverKnown, nil)

	_, err := d.Browse(context.Background(), discovery.BrowseRequest{Budget: 1}, func(discovery.Result) {})

	require.Error(t, err)
}

func TestBrowse_SendsTheSourceToTheMatchingProviderOnly(t *testing.T) {
	queries := make(chan provider.SearchRequest, 4)
	github := browseProvider("a")
	github.queries = queries
	other := &stubProvider{host: "gitlab.com", queries: queries}
	d := newDiscovery(t, []provider.Provider{github, other}, &stubManifold{resolve: resolvesTo("A")}, newVault(t), neverKnown, nil)

	_, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{withMaxStars(browseSource("github"), 9000)},
		Budget:  5,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	require.Len(t, queries, 1)
	assert.Equal(t, provider.SearchRequest{
		Unmarked:     true,
		Sort:         "stars",
		MinStars:     500,
		MaxStars:     9000,
		PushedWithin: 24 * time.Hour,
		Limit:        10,
	}, <-queries)
}

func TestBrowse_UnknownHost_IsReportedNotFatal(t *testing.T) {
	d := newDiscovery(t, []provider.Provider{browseProvider("a")}, &stubManifold{resolve: resolvesTo("A")}, newVault(t), neverKnown, nil)

	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("codeberg")},
		Budget:  5,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	require.Len(t, outcome.Providers, 1)
	assert.Equal(t, "codeberg", outcome.Providers[0].Host)
	assert.Equal(t, discovery.PassBrowse, outcome.Providers[0].Pass)
	assert.Equal(t, discovery.ReasonUnsupported, outcome.Providers[0].Reason)
	assert.Zero(t, outcome.Found)
}

func TestBrowse_MergesSourcesInOrderAndDedupes(t *testing.T) {
	p := browseProvider("a", "b")
	d := newDiscovery(t, []provider.Provider{p}, &stubManifold{resolve: resolvesTo("X")}, newVault(t), neverKnown, nil)

	var got collector
	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github.com"), browseSource("github")},
		Budget:  5,
	}, got.emit)
	require.NoError(t, err)

	assert.Equal(t, 2, outcome.Found)
	assert.Equal(t, 2, outcome.Verified)
	assert.Equal(t, []domain.Namespace{"github.com/acme/a", "github.com/acme/b"}, outcome.Order)
	assert.Len(t, got.all(), 2)
	assert.Len(t, outcome.Providers, 2)
}

func TestBrowse_BudgetCapsNewCandidatesInSearchOrder(t *testing.T) {
	m := &stubManifold{resolve: resolvesTo("X")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a", "b", "c", "d")}, m, newVault(t), neverKnown, nil)

	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  2,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Equal(t, 4, outcome.Found)
	assert.Equal(t, 2, outcome.Verified)
	assert.Equal(t, []domain.Namespace{"github.com/acme/a", "github.com/acme/b"}, outcome.Order)
	assert.ElementsMatch(t, []domain.Namespace{"github.com/acme/a@main", "github.com/acme/b@main"}, m.requests())
}

func TestBrowse_ZeroBudget_ResolvesNothingNew(t *testing.T) {
	m := &stubManifold{resolve: resolvesTo("X")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a")}, m, newVault(t), neverKnown, nil)

	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Empty(t, m.requests())
	assert.Empty(t, outcome.Order)
}

func TestBrowse_VaultFreshCandidate_BypassesBudgetAndHost(t *testing.T) {
	v := newVault(t)
	ctx := context.Background()
	require.NoError(t, v.PutArrow(ctx, "github.com/acme/a@v1.0.0", vault.ManifestFile{Content: []byte("x"), Filename: "ARROW.md"}))
	m := &stubManifold{resolve: resolvesTo("X"), parse: parsesTo("Cached A")}
	known := func(context.Context, domain.Namespace) (bool, error) { return true, nil }
	d := newDiscovery(t, []provider.Provider{browseProvider("a")}, m, v, known, nil)

	var got collector
	outcome, err := d.Browse(ctx, discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
	}, got.emit)
	require.NoError(t, err)

	assert.Empty(t, m.requests(), "a cached candidate never reaches the manifold")
	assert.Equal(t, 1, outcome.Verified)
	assert.Equal(t, []domain.Namespace{"github.com/acme/a"}, outcome.Order)
	results := got.all()
	require.Len(t, results, 1)
	assert.Equal(t, "Cached A", results[0].Arrow.Name)
	assert.Equal(t, domain.Namespace("github.com/acme/a@v1.0.0"), results[0].Arrow.Namespace)
	assert.Equal(t, domain.Namespace("github.com/acme/a"), results[0].Namespace)
	assert.Equal(t, 42, results[0].Stars)
	assert.True(t, results[0].InVault)
	assert.True(t, results[0].InCatalog)
}

func TestBrowse_UnparseableCachedManifest_IsResolvedAgain(t *testing.T) {
	v := newVault(t)
	ctx := context.Background()
	require.NoError(t, v.PutArrow(ctx, "github.com/acme/a@v1.0.0", vault.ManifestFile{Content: []byte("x"), Filename: "ARROW.md"}))
	m := &stubManifold{resolve: resolvesTo("X"), parse: func([]byte) (*domain.Arrow, error) { return nil, errors.New("bad") }}
	d := newDiscovery(t, []provider.Provider{browseProvider("a")}, m, v, neverKnown, nil)

	_, err := d.Browse(ctx, discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  1,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Equal(t, []domain.Namespace{"github.com/acme/a@main"}, m.requests())
}

func TestBrowse_ConfirmedAbsentCandidate_IsDroppedWithoutAHostRequest(t *testing.T) {
	v := newVault(t)
	ctx := context.Background()
	require.NoError(t, v.PutArrowNotFound(ctx, "github.com/acme/a@main", ""))
	m := &stubManifold{resolve: resolvesTo("X")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a", "b")}, m, v, neverKnown, nil)

	outcome, err := d.Browse(ctx, discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Equal(t, []domain.Namespace{"github.com/acme/b@main"}, m.requests())
	assert.Equal(t, 1, outcome.Skipped)
	assert.Equal(t, []domain.Namespace{"github.com/acme/b"}, outcome.Order)
}

func TestBrowse_NotFletchableOutcome_IsRecordedAsConfirmedAbsent(t *testing.T) {
	v := newVault(t)
	ctx := context.Background()
	m := &stubManifold{resolve: notFound}
	d := newDiscovery(t, []provider.Provider{browseProvider("a")}, m, v, neverKnown, nil)
	req := discovery.BrowseRequest{Sources: []discovery.BrowseSource{browseSource("github")}, Budget: 5}

	first, err := d.Browse(ctx, req, func(discovery.Result) {})
	require.NoError(t, err)
	second, err := d.Browse(ctx, req, func(discovery.Result) {})
	require.NoError(t, err)

	_, getErr := v.GetArrow(ctx, "github.com/acme/a@main")
	assert.ErrorIs(t, getErr, vault.ErrConfirmedAbsent)
	assert.Equal(t, 1, first.Skipped)
	assert.Equal(t, 1, second.Skipped)
	assert.Len(t, m.requests(), 1, "the second pass spends no request on a known miss")
}

func TestBrowse_TransientResolveFailure_IsNotRecordedAsAbsent(t *testing.T) {
	v := newVault(t)
	ctx := context.Background()
	m := &stubManifold{resolve: func(context.Context, domain.Namespace) (*domain.Arrow, []byte, string, error) {
		return nil, nil, "", manifoldresolver.ErrFetchFailed
	}}
	d := newDiscovery(t, []provider.Provider{browseProvider("a")}, m, v, neverKnown, nil)

	_, err := d.Browse(ctx, discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	_, getErr := v.GetArrow(ctx, "github.com/acme/a@main")
	assert.ErrorIs(t, getErr, vault.ErrNotCached)
}

func TestBrowse_FailingMarkerWrite_DoesNotFailThePass(t *testing.T) {
	m := &stubManifold{resolve: notFound}
	d := newDiscovery(t, []provider.Provider{browseProvider("a")}, m, &markerRefusingVault{Vault: newVault(t)}, neverKnown, nil)

	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
	}, func(discovery.Result) {})

	require.NoError(t, err)
	assert.Equal(t, 1, outcome.Skipped)
}

type markerRefusingVault struct {
	vault.Vault
}

func (m *markerRefusingVault) PutArrowNotFound(
	_ context.Context,
	_ domain.Namespace,
	_ string,
) error {
	return errors.New("disk full")
}

func TestBrowse_ProviderFailureIsReportedNotReturned(t *testing.T) {
	p := &stubProvider{host: "github.com", unmarkedErr: &provider.RateLimitedError{RetryAfter: time.Minute}}
	d := newDiscovery(t, []provider.Provider{p}, &stubManifold{resolve: resolvesTo("X")}, newVault(t), neverKnown, nil)

	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	require.Len(t, outcome.Providers, 1)
	assert.False(t, outcome.Providers[0].OK)
	assert.Equal(t, discovery.ReasonRateLimited, outcome.Providers[0].Reason)
	assert.Equal(t, discovery.PassBrowse, outcome.Providers[0].Pass)
}

func TestDiscover_NotFletchableOutcome_IsRecordedAsConfirmedAbsent(t *testing.T) {
	v := newVault(t)
	p := &stubProvider{host: "github.com", candidates: []provider.Candidate{candidate("github.com/acme/a", "main")}}
	d := newDiscovery(t, []provider.Provider{p}, &stubManifold{resolve: notFound}, v, neverKnown, nil)

	_, err := d.Discover(context.Background(), "a", func(discovery.Result) {})
	require.NoError(t, err)

	_, getErr := v.GetArrow(context.Background(), "github.com/acme/a@main")
	assert.ErrorIs(t, getErr, vault.ErrConfirmedAbsent)
}

func TestBrowse_WantStopsDispatchingOnceResultsReachIt(t *testing.T) {
	m := &stubManifold{resolve: absentFor("a")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a", "b", "c", "d", "e")}, m, newVault(t), neverKnown, oneAtATime)

	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
		Want:    2,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Equal(t, 2, outcome.Verified)
	assert.Equal(t, 1, outcome.Skipped)
	assert.Equal(t, []domain.Namespace{"github.com/acme/a@main", "github.com/acme/b@main", "github.com/acme/c@main"}, m.requests())
}

func TestBrowse_WantKeepsLookingPastFailuresUntilBudget(t *testing.T) {
	m := &stubManifold{resolve: absentFor("a", "b", "c", "d")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a", "b", "c", "d", "e")}, m, newVault(t), neverKnown, oneAtATime)

	outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  3,
		Want:    2,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Equal(t, 0, outcome.Verified)
	assert.Len(t, m.requests(), 3, "the budget stays the hard cap on new resolves")
}

func TestBrowse_WantCountsVaultFreshHits(t *testing.T) {
	v := newVault(t)
	ctx := context.Background()
	require.NoError(t, v.PutArrow(ctx, "github.com/acme/a@v1.0.0", vault.ManifestFile{Content: []byte("x"), Filename: "ARROW.md"}))
	m := &stubManifold{resolve: resolvesTo("X"), parse: parsesTo("Cached A")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a", "b", "c")}, m, v, neverKnown, oneAtATime)

	outcome, err := d.Browse(ctx, discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
		Want:    2,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Equal(t, 2, outcome.Verified)
	assert.Equal(t, []domain.Namespace{"github.com/acme/b@main"}, m.requests())
}

func TestBrowse_WantMetByVaultAloneResolvesNothing(t *testing.T) {
	v := newVault(t)
	ctx := context.Background()
	require.NoError(t, v.PutArrow(ctx, "github.com/acme/a@v1.0.0", vault.ManifestFile{Content: []byte("x"), Filename: "ARROW.md"}))
	m := &stubManifold{resolve: resolvesTo("X"), parse: parsesTo("Cached A")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a", "b")}, m, v, neverKnown, oneAtATime)

	outcome, err := d.Browse(ctx, discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
		Want:    1,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Equal(t, 1, outcome.Verified)
	assert.Empty(t, m.requests())
}

func TestBrowse_WantWithCancelledContext_DispatchesNothing(t *testing.T) {
	m := &stubManifold{resolve: resolvesTo("X")}
	d := newDiscovery(t, []provider.Provider{browseProvider("a", "b")}, m, newVault(t), neverKnown, oneAtATime)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := d.Browse(ctx, discovery.BrowseRequest{
		Sources: []discovery.BrowseSource{browseSource("github")},
		Budget:  5,
		Want:    2,
	}, func(discovery.Result) {})
	require.NoError(t, err)

	assert.Empty(t, m.requests())
}

type rawFilesHost struct {
	hosts.Host
	base string
}

func (h rawFilesHost) RawFileURL(
	_ domain.Namespace,
	ref string,
	file string,
) (string, error) {
	return h.base + "/" + ref + "/" + file, nil
}

func (h rawFilesHost) DefaultBranches() []string {
	return []string{"main", "master"}
}

type noRefs struct{}

func (noRefs) Refs(
	_ context.Context,
	_ domain.Namespace,
) (domain.RefSnapshot, error) {
	return domain.RefSnapshot{}, nil
}

func answerAll(
	t *testing.T,
	status int,
) hosts.Lookup {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return func(
		_ domain.Namespace,
	) (hosts.Host, bool) {
		return rawFilesHost{base: server.URL}, true
	}
}

func gitHost(
	t *testing.T,
) (string, <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	asked := make(chan struct{}, 1000)
	go func() {
		for conn, err := ln.Accept(); err == nil; conn, err = ln.Accept() {
			asked <- struct{}{}
			_ = conn.Close()
		}
	}()
	return ln.Addr().String(), asked
}

func TestBrowse_ManyRepositoriesWithoutAManifest_ClonesNone(
	t *testing.T,
) {
	const repositories = 60
	testCases := []struct {
		name   string
		status int
		branch string
	}{
		{name: "absent on the branch the host named", status: http.StatusNotFound, branch: "main"},
		{name: "absent on the guessed branches", status: http.StatusNotFound},
		{name: "the host of raw files fails", status: http.StatusInternalServerError, branch: "main"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			git, asked := gitHost(t)
			lookup := answerAll(t, tc.status)
			m := manifold.NewWithResolvers(manifoldresolver.New(time.Minute, lookup, t.TempDir()), noRefs{}, lookup)
			p := &stubProvider{host: git}
			for i := range repositories {
				ns := domain.Namespace(fmt.Sprintf("%s/popular/repo-%d", git, i))
				p.unmarkedCandidates = append(p.unmarkedCandidates, provider.Candidate{Namespace: ns, DefaultBranch: tc.branch})
			}
			d, err := discovery.New([]provider.Provider{p}, m, newVault(t), neverKnown, discovery.Config{})
			require.NoError(t, err)

			outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
				Sources: []discovery.BrowseSource{browseSource(git)},
				Budget:  repositories,
			}, func(discovery.Result) {})

			require.NoError(t, err)
			assert.Equal(t, repositories, outcome.Skipped)
			_, _, _, err = m.ResolveArrow(context.Background(), domain.Namespace(git+"/named/by-a-person"))
			require.Error(t, err)
			<-asked
			assert.LessOrEqual(t, len(asked), 1, "only what a person named goes to git")
		})
	}
}

func TestBrowse_HostThatAsksToWait_IsNotAskedForTheRest(
	t *testing.T,
) {
	refused := fmt.Errorf("raw: %w", &manifoldresolver.HostBusyError{RetryAfter: time.Minute})
	testCases := []struct {
		name        string
		found       []string
		snapshotErr error
		resolveErr  error
		searchErr   error
		wantWaits   map[string]time.Duration
		wantAsked   int
		wantSkipped int
	}{
		{name: "for manifests", found: []string{"a", "b", "c"}, resolveErr: refused, wantWaits: map[string]time.Duration{"github.com": time.Minute}, wantAsked: 1, wantSkipped: 3},
		{name: "for refs", found: []string{"a", "b", "c"}, snapshotErr: refused, resolveErr: errors.New("nobody asks for a manifest"), wantWaits: map[string]time.Duration{"github.com": time.Minute}, wantSkipped: 3},
		{name: "for searches", resolveErr: errors.New("nothing was found to ask for"), searchErr: &provider.RateLimitedError{Host: "github.com", RetryAfter: time.Hour}, wantWaits: map[string]time.Duration{"github.com": time.Hour}},
		{name: "another failure stops nobody", found: []string{"a", "b", "c"}, resolveErr: manifoldresolver.ErrFetchFailed, wantWaits: map[string]time.Duration{}, wantAsked: 3, wantSkipped: 3},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			p := browseProvider(tc.found...)
			p.unmarkedErr = tc.searchErr
			m := &stubManifold{snapshotErr: tc.snapshotErr, resolve: func(
				context.Context,
				domain.Namespace,
			) (*domain.Arrow, []byte, string, error) {
				return nil, nil, "", tc.resolveErr
			}}
			d := newDiscovery(t, []provider.Provider{p}, m, newVault(t), neverKnown, oneAtATime)

			outcome, err := d.Browse(context.Background(), discovery.BrowseRequest{
				Sources: []discovery.BrowseSource{browseSource("github")},
				Budget:  5,
			}, func(discovery.Result) {})

			require.NoError(t, err)
			assert.Equal(t, tc.wantWaits, outcome.Waits)
			assert.Len(t, m.requests(), tc.wantAsked)
			assert.Equal(t, tc.wantSkipped, outcome.Skipped)
		})
	}
}
