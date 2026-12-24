package starcheck_test

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type host struct {
	mocks.Manifold
	stars *int
	err   error

	mu       sync.Mutex
	requests []domain.Namespace
	arrived  chan struct{}
	gate     chan struct{}
}

func newHost() *host {
	gate := make(chan struct{})
	close(gate)
	return &host{arrived: make(chan struct{}, 1), gate: gate}
}

func (h *host) RepoMetadata(
	_ context.Context,
	ns domain.Namespace,
) (domain.RepoMetadata, error) {
	h.mu.Lock()
	h.requests = append(h.requests, ns)
	h.mu.Unlock()

	select {
	case h.arrived <- struct{}{}:
	default:
	}
	<-h.gate
	return domain.RepoMetadata{Stars: h.stars}, h.err
}

func (h *host) hold() {
	h.gate = make(chan struct{})
}

func (h *host) answer() {
	close(h.gate)
}

func (h *host) waitAsked() {
	<-h.arrived
}

func (h *host) asked() []domain.Namespace {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.requests
}
