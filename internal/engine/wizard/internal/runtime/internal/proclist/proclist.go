package proclist

import (
	"context"
	"time"
)

type Proclist interface {
	List(
		ctx context.Context,
	) ([]Entry, error)
	StartedAt(
		pid int,
	) (time.Time, error)
	Mark(
		pid int,
	) (int64, error)
	SameStart(
		a time.Time,
		b time.Time,
	) bool
}

func New() Proclist {
	return newSystem()
}
