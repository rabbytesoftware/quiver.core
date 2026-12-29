package workfs

import (
	"errors"
	"fmt"
)

var (
	ErrInUse      = errors.New("another program has it open")
	ErrMayBeInUse = errors.New("access was denied, another program may have it open")
)

func Explained(
	refusal error,
) error {
	reason := reasonOf(refusal)
	if reason == nil {
		return refusal
	}
	return fmt.Errorf("%w: %w", reason, refusal)
}
