package parentturn

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type hold struct {
	by   Holder
	over chan struct{}
}

func (h *hold) copied() *Holder {
	by := h.by
	return &by
}

func (h *hold) follow(
	extension domain.Namespace,
	parent domain.Namespace,
) {
	if h.by.isLeaving() && h.by.Arrow != parent {
		h.by.Extensions = without(h.by.Extensions, extension)
		return
	}
	if h.by.isLeaving() || h.by.Arrow != extension {
		return
	}
	h.by.Parent = parent
	close(h.over)
	h.over = make(chan struct{})
}

func without(
	extensions []domain.Namespace,
	gone domain.Namespace,
) []domain.Namespace {
	return slices.DeleteFunc(slices.Clone(extensions), func(extension domain.Namespace) bool { return extension == gone })
}
