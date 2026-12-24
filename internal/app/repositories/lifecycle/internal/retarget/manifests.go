package retarget

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Manifests interface {
	KeepTarget(
		ns domain.Namespace,
		target manifest.Fetched,
	) error
	Target(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched
}
