package bracket

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Manifests interface {
	KeepInstalled(
		ns domain.Namespace,
		installed manifest.Fetched,
	) error
	KeepTarget(
		ns domain.Namespace,
		target manifest.Fetched,
	) error
	Target(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched
}
