package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Deps interface {
	admission.Changes
	Installs

	TakeUnneeded(
		ctx context.Context,
		ns domain.Namespace,
	)
}
