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

func (r *ArrowRuntime) ValuesOf(
	isWanted func(variable string) bool,
) []string {
	var values []string
	for run := r.Execution; run != nil; run = run.Stopping {
		values = append(values, valuesIn(run.Variables, isWanted)...)
		if run.Beside != nil {
			values = append(values, valuesIn(run.Beside.Variables, isWanted)...)
		}
	}
	if r.LastReturn != nil {
		values = append(values, valuesIn(r.LastReturn.Variables, isWanted)...)
	}
	return values
}

func valuesIn(
	variables map[string]string,
	isWanted func(variable string) bool,
) []string {
	var values []string
	for name, value := range variables {
		if isWanted(name) {
			values = append(values, value)
		}
	}
	return values
}
