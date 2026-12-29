package discovery

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

const shortestWait = time.Minute

type hostWaits struct {
	mu    sync.Mutex
	until map[string]time.Time
}

func (w *hostWaits) left(
	host string,
) time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return time.Until(w.until[host])
}

func (w *hostWaits) note(
	host string,
	answer error,
) {
	wait, isAsked := askedWait(answer)
	if !isAsked {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.until == nil {
		w.until = map[string]time.Time{}
	}
	w.until[host] = time.Now().Add(max(wait, shortestWait))
}

func askedWait(
	answer error,
) (wait time.Duration, isAsked bool) {
	var busy *manifoldresolver.HostBusyError
	if errors.As(answer, &busy) {
		return busy.RetryAfter, true
	}
	var limited *provider.RateLimitedError
	if errors.As(answer, &limited) {
		return limited.RetryAfter, true
	}
	return 0, false
}

func (d *discovery) isAnyBusy(
	candidates []provider.Candidate,
	searched []ProviderOutcome,
) bool {
	isLimited := slices.ContainsFunc(searched, func(
		outcome ProviderOutcome,
	) bool {
		return outcome.Reason == ReasonRateLimited
	})
	return isLimited || slices.ContainsFunc(candidates, func(
		candidate provider.Candidate,
	) bool {
		return d.repos.left(candidate.Namespace.Domain()) > 0
	})
}

func (d *discovery) searchUnlessBusy(
	ctx context.Context,
	p provider.Provider,
	req provider.SearchRequest,
) ([]provider.Candidate, error) {
	if left := d.searches.left(p.Host()); left > 0 {
		return nil, &provider.RateLimitedError{Host: p.Host(), RetryAfter: left}
	}
	found, err := p.Search(ctx, req)
	d.searches.note(p.Host(), err)
	return found, err
}
