package entries

import (
	"errors"
	"fmt"
)

const (
	codeCorrupt     = 11
	codeNotDatabase = 26
	primaryCodeMask = 0xff
)

var (
	ErrDamaged = errors.New("eventstore: the file is damaged")
	ErrRead    = errors.New("eventstore: the file could not be read")
)

func ReadFailure(
	err error,
) error {
	coded, ok := errors.AsType[codedError](err)
	if !ok {
		return fmt.Errorf("%w: %w", ErrRead, err)
	}
	switch coded.Code() & primaryCodeMask {
	case codeCorrupt, codeNotDatabase:
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return fmt.Errorf("%w: %w", ErrRead, err)
}
