package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowRuntime struct {
	Ref            domain.Namespace
	State          domain.ArrowState
	Execution      *Execution
	LastReturn     *Return
	PendingDepSync *DepSyncInfo
}

type DepSyncInfo struct {
	AddedDeps   []domain.Namespace
	RemovedDeps []domain.Namespace
}

func (r *ArrowRuntime) ValuesOf(
	variable string,
) []string {
	var values []string
	for run := r.Execution; run != nil; run = run.Stopping {
		values = append(values, run.Variables[variable])
	}
	if r.LastReturn != nil {
		values = append(values, r.LastReturn.Variables[variable])
	}
	return values
}
