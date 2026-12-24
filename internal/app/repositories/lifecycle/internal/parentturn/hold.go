package parentturn

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type hold struct {
	by   Holder
	over chan struct{}
}

func (h *hold) follow(
	extension domain.Namespace,
	parent domain.Namespace,
) {
	if h.by.isLeaving() || h.by.Arrow != extension {
		return
	}
	h.by.Parent = parent
	close(h.over)
	h.over = make(chan struct{})
}
