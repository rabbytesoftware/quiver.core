package mocks

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type Router struct {
	mu      sync.Mutex
	asked   []string
	refusal error
}

var _ strategies.Strategy = (*Router)(nil)

func (r *Router) Refuse(
	refusal error,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refusal = refusal
}

func (r *Router) Asked() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	asked := r.asked
	r.asked = nil
	return asked
}

func (r *Router) Name() string {
	return "stand-in router"
}

func (r *Router) Available(
	_ context.Context,
) bool {
	return true
}

func (r *Router) Forward(
	_ context.Context,
	port int,
	protocol netbridge.Protocol,
	lease time.Duration,
) error {
	return r.record(fmt.Sprintf("open %d %s for %s", port, protocol, lease))
}

func (r *Router) Reverse(
	_ context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	return r.record(fmt.Sprintf("close %d %s", port, protocol))
}

func (r *Router) record(
	request string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, request)
	return r.refusal
}
