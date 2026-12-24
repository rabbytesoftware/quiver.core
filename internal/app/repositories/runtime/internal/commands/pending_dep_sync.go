package commands

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func preservePendingDepSync(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.DepSyncInfo {
	if current == nil {
		return nil
	}
	return current.PendingDepSync
}

func touchedDeps(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.DepSyncInfo {
	pending := preservePendingDepSync(current)
	if pending == nil {
		return nil
	}
	touched := slices.Concat(pending.AddedDeps, pending.RemovedDeps)
	if len(touched) == 0 {
		return nil
	}
	return &domainRuntime.DepSyncInfo{RemovedDeps: touched}
}
