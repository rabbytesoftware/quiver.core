package parentturn

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Holder struct {
	Arrow domain.Namespace
	Doing domain.ArrowState
	JobID string
}
