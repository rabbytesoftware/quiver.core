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
	adoption atomic.Pointer[adoption]
	answered atomic.Bool
	left     chan struct{}
	leaving  sync.Once
}

func newHandover() *handover {
	return &handover{left: make(chan struct{})}
}

func (h *handover) adopted(
	arrow domain.Namespace,
	commit string,
) {
	h.adoption.Store(&adoption{arrow: arrow.BareNamespace(), commit: commit})
}

func (h *handover) isOf(
	ns domain.Namespace,
) bool {
	adopted := h.adoption.Load()
	return adopted != nil && ns.BareNamespace() == adopted.arrow
}

func (h *handover) runs() string {
	return h.adoption.Load().commit
}

func (h *handover) answer() {
	h.answered.Store(true)
}

func (h *handover) isDecided(
	ns domain.Namespace,
) bool {
	return !h.isOf(ns) || (h.answered.Load() && h.runs() != "")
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
