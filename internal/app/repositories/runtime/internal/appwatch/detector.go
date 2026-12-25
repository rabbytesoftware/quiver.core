package appwatch

import (
	"context"

	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type detector interface {
	Detect(
		ctx context.Context,
		requests []wizardPkg.DetectRequest,
	) ([]wizardPkg.Detection, error)
}
