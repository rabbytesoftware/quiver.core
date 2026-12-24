package runtimeinternal

import "context"

type ender interface {
	EndProcess(
		ctx context.Context,
		pid int,
	) error
}
