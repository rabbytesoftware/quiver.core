//go:build windows

package workfs

import (
	"errors"

	"golang.org/x/sys/windows"
)

func reasonOf(
	refusal error,
) error {
	if errors.Is(refusal, windows.ERROR_SHARING_VIOLATION) || errors.Is(refusal, windows.ERROR_LOCK_VIOLATION) {
		return ErrInUse
	}
	if errors.Is(refusal, windows.ERROR_ACCESS_DENIED) {
		return ErrMayBeInUse
	}
	return nil
}
