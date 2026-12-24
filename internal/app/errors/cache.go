package errors

import (
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func FromCache(
	err error,
) error {
	if errors.Is(err, vault.ErrWorkDirCollision) {
		return fmt.Errorf("cache manifest: another identity's workdir occupies its path, remove that identity first: %w: %w", ErrAlreadyExists, err)
	}
	return fmt.Errorf("cache manifest: %w", err)
}
