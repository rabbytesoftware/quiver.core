package row

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func PendingOrNone(
	pending domainRuntime.DepSyncInfo,
) *domainRuntime.DepSyncInfo {
	if len(pending.All()) == 0 {
		return nil
	}
	return &pending
}

func TouchedByUpdate(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.DepSyncInfo {
	pending := current.PendingDeps()
	return PendingOrNone(domainRuntime.DepSyncInfo{RemovedDeps: pending.Unkept(), KeptDeps: pending.KeptDeps})
}

func TouchedByInstall(
	current *domainRuntime.ArrowRuntime,
) *domainRuntime.DepSyncInfo {
	return PendingOrNone(domainRuntime.DepSyncInfo{RemovedDeps: current.PendingDeps().All()})
}

func PendingAfterRun(
	current *domainRuntime.ArrowRuntime,
	outcome domainRuntime.ExecutionOutcome,
) *domainRuntime.DepSyncInfo {
	if current.Execution.Method != domain.MethodUpdate || outcome != domainRuntime.ExecutionOutcomeSuccess {
		return current.PendingDepSync
	}
	return PendingOrNone(domainRuntime.DepSyncInfo{KeptDeps: current.PendingDeps().All()})
}
