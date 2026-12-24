package mocks

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type Clocked struct {
	runtime.Runtime
	Began time.Time
	Since time.Time
}

func (c Clocked) BeganAt(
	int,
) (time.Time, error) {
	return c.Began, nil
}

func (c Clocked) TakenSince(
	int,
) (time.Time, error) {
	return c.Since, nil
}
