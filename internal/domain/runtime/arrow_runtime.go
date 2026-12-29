package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowRuntime struct {
	Ref            domain.Namespace
	State          domain.ArrowState
	Execution      *Execution
	LastReturn     *Return
	PendingDepSync *DepSyncInfo
	SideRun        *Execution `json:",omitempty"`
	LastSideReturn *Return    `json:",omitempty"`
	Process        *Process   `json:",omitempty"`
	Unended        Processes  `json:",omitempty"`
}

type DepSyncInfo struct {
	AddedDeps   []domain.Namespace
	RemovedDeps []domain.Namespace
}

func (r ArrowRuntime) Run(
	executionID string,
) *Execution {
	if r.Execution == nil || r.Execution.ID == executionID {
		return r.Execution
	}
	if stopped := r.Execution.Stops; stopped != nil && stopped.ID == executionID {
		return stopped
	}
	return nil
}
