package moving

import (
	"errors"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func GiveUpOn(
	err error,
) error {
	if !isLasting(err) {
		return err
	}
	return &AbandonedError{cause: err}
}

func isLasting(
	err error,
) bool {
	return slices.ContainsFunc([]error{
		vault.ErrWorkDirTaken,
		vault.ErrInvalidNamespace,
		apperrors.ErrAlreadyExists,
		apperrors.ErrNotFound,
		apperrors.ErrChannelNotFound,
		apperrors.ErrReleaseMoved,
		apperrors.ErrInvalidNamespace,
		apperrors.ErrInvalidManifest,
	}, func(cause error) bool { return errors.Is(err, cause) })
}
