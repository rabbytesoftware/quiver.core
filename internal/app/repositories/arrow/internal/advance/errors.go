package advance

import (
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

// appSentinels are the app-layer classifications an error may already carry.
// MapResolveErr consults them so a precise classification made downstream is
// not overwritten by this one.
var appSentinels = []error{
	apperrors.ErrNotFound,
	apperrors.ErrAlreadyExists,
	apperrors.ErrStateViolation,
	apperrors.ErrMethodNotFound,
	apperrors.ErrFetchFailed,
	apperrors.ErrInvalidNamespace,
	apperrors.ErrDependentsExist,
	apperrors.ErrInvalidManifest,
	apperrors.ErrPlatformNotSupported,
	apperrors.ErrMissingVariable,
	apperrors.ErrReservedVariable,
	apperrors.ErrInvalidConfig,
}

func MapResolveErr(
	err error,
) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, ruleset.ErrNoSupportedPlatform):
		return fmt.Errorf("%w: %w", apperrors.ErrPlatformNotSupported, err)
	case errors.Is(err, ruleset.ErrInvalidManifest):
		return fmt.Errorf("%w: %w", apperrors.ErrInvalidManifest, err)
	case errors.Is(err, manifoldresolver.ErrNotFound):
		return fmt.Errorf("%w: %w", apperrors.ErrNotFound, err)
	}

	if isClassified(err) {
		return err
	}
	return fmt.Errorf("%w: %w", apperrors.ErrFetchFailed, err)
}

func isClassified(
	err error,
) bool {
	return slices.ContainsFunc(appSentinels, func(sentinel error) bool {
		return errors.Is(err, sentinel)
	})
}
