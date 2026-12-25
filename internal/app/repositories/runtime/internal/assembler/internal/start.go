package assemblerinternal

import (
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func refuseStart(
	arrow *domain.Arrow,
	host domain.OS,
) error {
	switch arrow.StartBlock(host) {
	case domain.StartBlockNone:
		return nil
	case domain.StartBlockNoTarget:
		return fmt.Errorf("start %s: %w", arrow.Namespace, apperrors.ErrPlatformNotSupported)
	case domain.StartBlockNoSteps:
		return methodNotFound()
	case domain.StartBlockNoApp:
		return fmt.Errorf("start %s: %w", arrow.Namespace, apperrors.ErrNoApp)
	}
	return methodNotFound()
}
