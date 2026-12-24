package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowRuntime struct {
	Ref            domain.Namespace
	State          domain.ArrowState
	Execution      *Execution
	LastReturn     *Return
	PendingDepSync *DepSyncInfo
}

func (r ArrowRuntime) HasSkippedSteps() bool {
	if r.Execution != nil {
		return r.Execution.StepsSkipped
	}
	return r.LastReturn != nil && r.LastReturn.StepsSkipped
}

func (r ArrowRuntime) NeedsDependencies() bool {
	return r.PendingDepSync != nil && len(r.PendingDepSync.AddedDeps) > 0
}
