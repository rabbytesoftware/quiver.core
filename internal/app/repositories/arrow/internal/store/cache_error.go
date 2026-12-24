package store

import (
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func CacheError(
	err error,
) error {
	if errors.Is(err, vault.ErrWorkDirCollision) {
		return fmt.Errorf("cache manifest: another identity's workdir occupies its path, remove that identity first: %w: %w", apperrors.ErrAlreadyExists, err)
	}
	return fmt.Errorf("cache manifest: %w", err)
}
