package runtimeinternal

import "time"

type processes interface {
	ProcessAlive(
		pid int,
	) bool
	IsSameProcess(
		pid int,
		startedAt time.Time,
	) bool
	ender
}
