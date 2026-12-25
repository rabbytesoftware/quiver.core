package settle

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Manifests interface {
	Installed(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched
	Target(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched
	ForgetInstalled(
		ns domain.Namespace,
	) error
}
