package retarget

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
)

type TargetDeps interface {
	moving.Deps
	admission.Changes
}
