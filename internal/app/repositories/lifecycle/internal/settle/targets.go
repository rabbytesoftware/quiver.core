package settle

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Targets interface {
	Pending(
		ns domain.Namespace,
	) bool
	Take(
		ns domain.Namespace,
	) (domain.Available, bool)
}
