package appwatch

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type detector interface {
	Detect(
		ctx context.Context,
		requests []wizardPkg.DetectRequest,
	) ([]wizardPkg.Detection, error)
}

type folders interface {
	WorkDir(
		ctx context.Context,
		ns domain.Namespace,
	) (string, error)
}
