package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowRuntime struct {
	Ref            domain.Namespace
	State          domain.ArrowState
	Execution      *Execution
	LastReturn     *Return
	PendingDepSync *DepSyncInfo
}

func (r *ArrowRuntime) HasSkippedSteps() bool {
	if r.Execution != nil {
		return r.Execution.StepsSkipped
	}
	return r.LastReturn != nil && r.LastReturn.StepsSkipped
}

func (r *ArrowRuntime) NeedsDependencies() bool {
	return len(r.PendingDeps().AddedDeps) > 0
}

func (r *ArrowRuntime) PendingDeps() DepSyncInfo {
	if r == nil || r.PendingDepSync == nil {
		return DepSyncInfo{}
	}
	return *r.PendingDepSync
}
