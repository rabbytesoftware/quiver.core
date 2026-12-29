package resolver

import "errors"

func IsFinal(
	err error,
) bool {
	var busy *HostBusyError
	return errors.Is(err, ErrRepositoryTooLarge) || errors.Is(err, ErrManifestTooLarge) || errors.As(err, &busy)
}
