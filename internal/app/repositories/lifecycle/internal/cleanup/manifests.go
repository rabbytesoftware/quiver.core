package cleanup

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Manifests interface {
	Unrestored() []domain.Namespace
}
