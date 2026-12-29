package manifold

import (
	"errors"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

func isFinal(
	err error,
) bool {
	var busy *resolver.HostBusyError
	tooLarge := errors.Is(err, resolver.ErrRepositoryTooLarge) || errors.Is(err, resolver.ErrManifestTooLarge)
	return tooLarge || errors.Is(err, ErrInvalidManifest) || errors.As(err, &busy)
}
