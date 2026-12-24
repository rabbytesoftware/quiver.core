package retarget

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (w *world) Add(
	names []domain.Namespace,
) (drop func()) {
	w.needed = names
	return func() { w.needed = nil }
}
