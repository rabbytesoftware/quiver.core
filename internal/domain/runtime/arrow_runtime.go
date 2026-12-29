package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowRuntime struct {
	Ref            domain.Namespace
	State          domain.ArrowState
	Execution      *Execution
	LastReturn     *Return
	PendingDepSync *DepSyncInfo
}

func (r ArrowRuntime) Ports() []string {
	if r.Execution == nil {
		return nil
	}
	return r.Execution.Ports
}

func (r *ArrowRuntime) NeedsDependencies() bool {
	return r.PendingDepSync != nil
}

type DepSyncInfo struct {
	AddedDeps   []domain.Namespace
	RemovedDeps []domain.Namespace
}
