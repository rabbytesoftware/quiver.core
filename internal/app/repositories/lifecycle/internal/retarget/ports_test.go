package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (w *world) Reassign(
	_ context.Context,
	from string,
	to string,
) error {
	if err := w.call("ports"); err != nil {
		return err
	}
	handOver(w.ports, domain.Namespace(from), domain.Namespace(to))
	return nil
}
