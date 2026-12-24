package assemblerinternal

import (
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func WorkDirError(
	ns domain.Namespace,
	err error,
) error {
	if errors.Is(err, vault.ErrWorkDirCollision) {
		err = fmt.Errorf("another identity's folder occupies its path, remove that identity first: %w: %w", apperrors.ErrAlreadyExists, err)
	}
	return fmt.Errorf("workdir %s: %w: %w", ns, apperrors.ErrWorkDirUnavailable, err)
}
