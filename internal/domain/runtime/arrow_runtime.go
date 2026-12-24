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
}

type DepSyncInfo struct {
	AddedDeps   []domain.Namespace
	RemovedDeps []domain.Namespace
}
