package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/version"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	moving.Arrow
	admission.Arrow
	version.Arrow

	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
