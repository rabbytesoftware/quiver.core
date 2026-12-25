package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dependents interface {
	admission.Dependents

	HasInstalledDependent(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
}
