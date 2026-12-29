package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowRuntime struct {
	Ref            domain.Namespace
	State          domain.ArrowState
	Execution      *Execution
	LastReturn     *Return
	PendingDepSync *DepSyncInfo
}

func (r *ArrowRuntime) StateAtRest() domain.ArrowState {
	if r == nil {
		return domain.ArrowStateAbsent
	}
	if r.State == domain.ArrowStateRunning && r.Execution.WasOpenedByHand() {
		return domain.ArrowStateReady
	}
	return r.State
}

type DepSyncInfo struct {
	AddedDeps   []domain.Namespace
	RemovedDeps []domain.Namespace
}
