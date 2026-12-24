package settle

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const handoverTimeout = time.Minute

type handover struct {
	arrow    atomic.Pointer[domain.Namespace]
	answered atomic.Bool
	left     chan struct{}
	leaving  sync.Once
}

func newHandover() *handover {
	return &handover{left: make(chan struct{})}
}

func (h *handover) adopted(
	arrow domain.Namespace,
) {
	bare := arrow.BareNamespace()
	h.arrow.Store(&bare)
}

func (h *handover) isOf(
	ns domain.Namespace,
) bool {
	adopted := h.arrow.Load()
	return adopted != nil && ns.BareNamespace() == *adopted
}

func (h *handover) answer() {
	h.answered.Store(true)
}

func (h *handover) isDecided(
	ns domain.Namespace,
) bool {
	return !h.isOf(ns) || h.answered.Load()
}

func (h *handover) leave() {
	h.leaving.Do(func() { close(h.left) })
}

func (h *handover) hasBegun(
	ctx context.Context,
) bool {
	select {
	case <-h.left:
		return true
	case <-ctx.Done():
		return true
	case <-time.After(handoverTimeout):
		return false
	}
}
