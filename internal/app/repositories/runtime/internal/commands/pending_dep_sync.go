package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

func pendingOrNone(
	pending domainRuntime.DepSyncInfo,
) *domainRuntime.DepSyncInfo {
	if len(pending.All()) == 0 {
		return nil
	}
	return &pending
}

func touchedByUpdate(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.DepSyncInfo {
	pending := current.PendingDeps()
	return pendingOrNone(domainRuntime.DepSyncInfo{RemovedDeps: pending.Unkept(), KeptDeps: pending.KeptDeps})
}

func touchedByInstall(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.DepSyncInfo {
	return pendingOrNone(domainRuntime.DepSyncInfo{RemovedDeps: current.PendingDeps().All()})
}

func pendingAfterRun(
	current *domainRuntime.ArrowRuntime,
	outcome domainRuntime.ExecutionOutcome,
) *domainRuntime.DepSyncInfo {
	if current.Execution.Method != domain.MethodUpdate || outcome != domainRuntime.ExecutionOutcomeSuccess {
		return current.PendingDepSync
	}
	return pendingOrNone(domainRuntime.DepSyncInfo{KeptDeps: current.PendingDeps().All()})
}
