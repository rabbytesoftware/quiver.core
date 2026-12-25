package workfs

import (
	"errors"
	"fmt"
)

var ErrInUse = errors.New("another program has it open")

func Explained(
	refusal error,
) error {
	if !isInUse(refusal) {
		return refusal
	}
	return fmt.Errorf("%w: %w", ErrInUse, refusal)
}
