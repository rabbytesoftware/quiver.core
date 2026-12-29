package wizard

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (w *wizard) patienceOf(
	method string,
) time.Duration {
	if method == domain.MethodExecute {
		return 0
	}
	return w.patience
}
