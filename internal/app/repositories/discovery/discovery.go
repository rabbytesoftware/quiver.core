// Package discovery turns a query into verified arrows: it asks every provider
// for candidates, proves each one by fetching and parsing its manifest, and
// writes the proven ones to the vault.
package discovery

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery/internal/extensionsearch"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const defaultFetchConcurrency = 8

// Discovery searches git hosts for arrows and verifies what it finds.
type Discovery interface {
	Discover(
		ctx context.Context,
		q Query,
		emit func(Result),
	) (Outcome, error)

	Browse(
		ctx context.Context,
		req BrowseRequest,
		emit func(Result),
	) (Outcome, error)
}

type Query struct {
	Text          string
	Extends       domain.Namespace
	ExtensionType string
}

// KnownFn reports whether the catalog already holds a bare namespace. An error
// costs the caller the flag, never the result.
type KnownFn func(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error)

type Config struct {
	Topics           []string
	PerProviderLimit int
	FetchConcurrency int
	Unmarked         UnmarkedConfig
	Library          func(ctx context.Context, ns domain.Namespace) ([]domain.Arrow, error)
}

type UnmarkedConfig struct {
	MinStars   int
	ProbeLimit int
}

type discovery struct {
	providers   []provider.Provider
	manifold    manifold.Manifold
	patient     manifold.Patient
	vault       vault.Vault
	known       KnownFn
	topics      []string
	limit       int
	concurrency int
	unmarked    UnmarkedConfig
	library     func(ctx context.Context, ns domain.Namespace) ([]domain.Arrow, error)
}

// New builds the pipeline. known may be nil, in which case nothing is ever
// flagged as already in the catalog.
func New(
	providers []provider.Provider,
	m manifold.Manifold,
	v vault.Vault,
	known KnownFn,
	cfg Config,
) (Discovery, error) {
	if m == nil {
		return nil, fmt.Errorf("discovery: no manifold configured")
	}
	if v == nil {
		return nil, fmt.Errorf("discovery: no vault configured")
	}

	concurrency := cfg.FetchConcurrency
	if concurrency <= 0 {
		concurrency = defaultFetchConcurrency
	}

	return &discovery{
		providers:   searchable(providers),
		manifold:    m,
		patient:     m.Patient(),
		vault:       v,
		known:       known,
		topics:      cfg.Topics,
		limit:       cfg.PerProviderLimit,
		concurrency: concurrency,
		unmarked:    cfg.Unmarked,
		library:     cfg.Library,
	}, nil
}

// searchable keeps the providers that can answer a query. Every platform is a
// provider so its manifests stay fetchable, but only some hosts expose a search
// API; asking the rest would produce a guaranteed failure reported as a
// provider outcome, which reads as a broken host rather than one that was never
// asked.
func searchable(
	providers []provider.Provider,
) []provider.Provider {
	found := make([]provider.Provider, 0, len(providers))
	for _, p := range providers {
		if !p.CanSearch() {
			continue
		}
		found = append(found, p)
	}
	return found
}

func (d *discovery) Discover(
	ctx context.Context,
	q Query,
	emit func(Result),
) (Outcome, error) {
	query := strings.TrimSpace(q.Text)
	if query == "" {
		return Outcome{}, fmt.Errorf("discovery: query text is empty")
	}
	topics, accepts, err := d.wanted(ctx, q)
	if err != nil {
		return Outcome{}, err
	}

	candidates, outcomes := d.search(ctx, query, topics)
	unique := dedupe(candidates)
	counted := d.verify(ctx, unique, newStream(emit, accepts))
	outcome := Outcome{Found: len(unique), Verified: counted.verified, Skipped: counted.skipped, Providers: outcomes}
	if q.Extends != "" {
		return outcome, nil
	}

	unmarked, unmarkedOutcomes, unmarkedTally := d.discoverUnmarked(ctx, query, unique, emit)
	outcome.Found += len(unmarked)
	outcome.Verified += unmarkedTally.verified
	outcome.Skipped += unmarkedTally.skipped
	outcome.Providers = append(outcome.Providers, unmarkedOutcomes...)
	return outcome, nil
}

func (d *discovery) wanted(
	ctx context.Context,
	q Query,
) (topics []string, accepts func(domain.Arrow) bool, err error) {
	if q.Extends == "" {
		return d.topics, everyArrow, nil
	}
	versions, err := d.library(ctx, q.Extends)
	if err != nil {
		return nil, nil, fmt.Errorf("discovery: versions of %s: %w", q.Extends, err)
	}
	extensions := extensionsearch.New(q.Extends, q.ExtensionType, versions)
	return []string{extensions.Topic()}, extensions.Accepts, nil
}

func (d *discovery) discoverUnmarked(
	ctx context.Context,
	query string,
	tagged []provider.Candidate,
	emit func(Result),
) ([]provider.Candidate, []ProviderOutcome, tally) {
	candidates, outcomes := d.searchUnmarked(ctx, query)
	capped := capUnmarked(candidates, tagged, d.unmarked.ProbeLimit)

	return capped, outcomes, d.verify(ctx, capped, newStream(emit, everyArrow))
}

func capUnmarked(
	candidates []provider.Candidate,
	tagged []provider.Candidate,
	limit int,
) []provider.Candidate {
	seen := make(map[domain.Namespace]struct{}, len(tagged))
	for _, candidate := range tagged {
		seen[candidate.Namespace.BareNamespace()] = struct{}{}
	}

	unique := make([]provider.Candidate, 0, len(candidates))
	for _, candidate := range dedupe(candidates) {
		if _, dup := seen[candidate.Namespace.BareNamespace()]; dup {
			continue
		}
		unique = append(unique, candidate)
	}

	if limit > 0 && len(unique) > limit {
		return unique[:limit]
	}
	return unique
}

func (d *discovery) search(
	ctx context.Context,
	query string,
	topics []string,
) ([]provider.Candidate, []ProviderOutcome) {
	return d.runSearch(ctx, provider.SearchRequest{
		Text:   query,
		Topics: topics,
		Limit:  d.limit,
	}, PassTagged)
}

func (d *discovery) searchUnmarked(
	ctx context.Context,
	query string,
) ([]provider.Candidate, []ProviderOutcome) {
	return d.runSearch(ctx, provider.SearchRequest{
		Text:     query,
		Unmarked: true,
		MinStars: d.unmarked.MinStars,
		Limit:    d.unmarked.ProbeLimit * 2,
	}, PassUnmarked)
}

func (d *discovery) runSearch(
	ctx context.Context,
	req provider.SearchRequest,
	pass string,
) ([]provider.Candidate, []ProviderOutcome) {
	return d.searchOn(ctx, d.providers, req, pass)
}

func (d *discovery) searchOn(
	ctx context.Context,
	providers []provider.Provider,
	req provider.SearchRequest,
	pass string,
) ([]provider.Candidate, []ProviderOutcome) {
	found := make([][]provider.Candidate, len(providers))
	outcomes := make([]ProviderOutcome, len(providers))

	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			candidates, err := p.Search(ctx, req)
			found[i] = candidates
			outcome := outcomeOf(p.Host(), candidates, err)
			outcome.Pass = pass
			outcomes[i] = outcome
		}()
	}
	wg.Wait()

	return slices.Concat(found...), outcomes
}

// dedupe keeps the first candidate seen for each bare namespace: two hosts can
// answer for the same repository, and a repository is one arrow regardless of
// which ref a provider happened to name.
func dedupe(
	candidates []provider.Candidate,
) []provider.Candidate {
	seen := make(map[domain.Namespace]struct{}, len(candidates))
	unique := make([]provider.Candidate, 0, len(candidates))

	for _, candidate := range candidates {
		bare := candidate.Namespace.BareNamespace()
		if _, ok := seen[bare]; ok {
			continue
		}
		seen[bare] = struct{}{}
		unique = append(unique, candidate)
	}
	return unique
}

type tally struct {
	verified int
	skipped  int
}

type counters struct {
	mu    sync.Mutex
	tally tally
}

func (c *counters) add(
	verified bool,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if verified {
		c.tally.verified++
		return
	}
	c.tally.skipped++
}

func (c *counters) reached(
	goal int,
) bool {
	if goal <= 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tally.verified >= goal
}

func (c *counters) read() tally {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tally
}

func (d *discovery) verify(
	ctx context.Context,
	candidates []provider.Candidate,
	stream *stream,
) tally {
	return d.verifyUntil(ctx, candidates, stream, 0)
}

func (d *discovery) verifyUntil(
	ctx context.Context,
	candidates []provider.Candidate,
	stream *stream,
	goal int,
) tally {
	slots := make(chan struct{}, d.concurrency)

	var counted counters
	var wg sync.WaitGroup

	for _, candidate := range candidates {
		if counted.reached(goal) || !acquire(ctx, slots) {
			break
		}
		if counted.reached(goal) {
			<-slots
			break
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			counted.add(d.verifyOne(ctx, candidate, stream))
		}()
	}

	wg.Wait()
	return counted.read()
}

// acquire takes a fetch slot, reporting false once the context is done. The
// explicit Err check comes first because a select whose cases are both ready
// picks at random, which would let a cancelled pass dispatch more work.
func acquire(
	ctx context.Context,
	slots chan struct{},
) bool {
	if ctx.Err() != nil {
		return false
	}

	select {
	case <-ctx.Done():
		return false
	case slots <- struct{}{}:
		return true
	}
}

func (d *discovery) verifyOne(
	ctx context.Context,
	candidate provider.Candidate,
	stream *stream,
) bool {
	bare := candidate.Namespace.BareNamespace()
	resolvedNs := bare.WithRef(candidate.DefaultBranch)

	snap, snapErr := d.patient.Snapshot(ctx, bare)
	arrow, raw, filename, err := d.patient.ResolveFoundArrow(ctx, resolvedNs)
	if err != nil {
		d.recordAbsent(ctx, resolvedNs, err)
		return false
	}

	if arrow.Namespace.BareNamespace() == bare {
		resolvedNs = arrow.Namespace
	}
	arrow.Namespace = resolvedNs
	if !stream.accepts(*arrow) {
		return false
	}

	inCatalog := d.inCatalog(ctx, arrow.Namespace)
	inVault := d.inVault(ctx, arrow.Namespace)

	commit := ""
	if snapErr == nil {
		commit = snap.Tags[resolvedNs.Ref()]
	}
	if err := d.index(ctx, arrow, raw, filename, commit, candidate); err != nil {
		return false
	}

	stream.send(Result{
		Arrow:     *arrow,
		Namespace: bare,
		Stars:     candidate.Stars,
		Source:    candidate.Source,
		InCatalog: inCatalog,
		InVault:   inVault,
	})
	return true
}

func (d *discovery) index(
	ctx context.Context,
	arrow *domain.Arrow,
	raw []byte,
	filename string,
	commit string,
	candidate provider.Candidate,
) error {
	return d.vault.PutArrow(ctx, arrow.Namespace, vault.ManifestFile{
		Content:  raw,
		Filename: filename,
		Ref:      arrow.Namespace.Ref(),
		Commit:   commit,
		Meta: &vault.IndexMeta{
			Arrow:  arrow.ArrowMeta,
			OS:     supportedOS(arrow.Targets),
			Stars:  candidate.Stars,
			Source: candidate.Source,
			Branch: candidate.DefaultBranch,
		},
	})
}

// inCatalog asks the catalog rather than a previous response, so the flag is
// correct regardless of what the client did before. A lookup failure costs the
// flag, not the result.
func (d *discovery) inCatalog(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	if d.known == nil {
		return false
	}

	known, err := d.known(ctx, ns.BareNamespace())
	return err == nil && known
}

// inVault asks for the exact ref, not the bare namespace: the index is per-ref,
// and having seen one ref of a repository says nothing about the one this pass
// resolved.
func (d *discovery) inVault(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	_, err := d.vault.GetArrow(ctx, ns)
	return err == nil
}

func supportedOS(
	targets map[domain.OS]domain.Target,
) []domain.OS {
	oses := make([]domain.OS, 0, len(targets))
	for os := range targets {
		oses = append(oses, os)
	}
	slices.Sort(oses)
	return oses
}
