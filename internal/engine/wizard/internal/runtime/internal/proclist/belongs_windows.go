//go:build windows

package proclist

import (
	"time"

	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
)

type belongs func(
	process windows.Handle,
	started time.Time,
) bool

func isProcess(
	process domainRuntime.ProcessID,
) belongs {
	return func(
		_ windows.Handle,
		started time.Time,
	) bool {
		return identityOf(process.PID, started) == process
	}
}

func startedSince(
	parent time.Time,
) belongs {
	return func(
		_ windows.Handle,
		started time.Time,
	) bool {
		return !started.Before(parent)
	}
}

func isMemberOf(
	held *job.Job,
) belongs {
	return func(
		process windows.Handle,
		_ time.Time,
	) bool {
		return held.Has(process)
	}
}
