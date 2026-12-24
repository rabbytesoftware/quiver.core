package runtimeinternal

import (
	"context"
	"time"
)

type processes interface {
	ProcessAlive(
		pid int,
	) bool
	IsSameProcess(
		pid int,
		startedAt time.Time,
	) bool
	EndProcess(
		ctx context.Context,
		pid int,
	) error
}
