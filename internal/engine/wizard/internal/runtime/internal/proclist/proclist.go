package proclist

import (
	"context"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Proclist interface {
	List(
		ctx context.Context,
	) ([]Entry, error)
	Identify(
		pid int,
	) (domainRuntime.ProcessID, error)
	BeganAt(
		pid int,
	) (time.Time, error)
	TakenSince(
		pid int,
	) (time.Time, error)
	IsRunning(
		process domainRuntime.ProcessID,
	) bool
	Describe(
		processes []domainRuntime.ProcessID,
	) []Entry
	Successors(
		process domainRuntime.Process,
	) ([]domainRuntime.ProcessID, error)
	Family(
		process domainRuntime.Process,
		known []domainRuntime.ProcessID,
	) ([]domainRuntime.ProcessID, error)
}

func New() Proclist {
	return newSystem()
}
