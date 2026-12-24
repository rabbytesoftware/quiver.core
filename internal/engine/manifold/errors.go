package manifold

import (
	"errors"
)

var (
	ErrArrowNotInCollection = errors.New("manifold: arrow not found in its collection")
	ErrNoHost               = errors.New("manifold: no host serves this namespace")
)
