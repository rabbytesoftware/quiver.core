package runtime

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ArrowRuntime struct {
	Ref            domain.Namespace
	State          domain.ArrowState
	Execution      *Execution
	LastReturn     *Return
	LastJobReturn  *Return `json:",omitempty"`
	PendingDepSync *DepSyncInfo
	SideRun        *Execution `json:",omitempty"`
	LastSideReturn *Return    `json:",omitempty"`
	Process        *Process   `json:",omitempty"`
	Unended        Processes  `json:",omitempty"`
	NeedsLeft      bool       `json:",omitempty"`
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

func (r ArrowRuntime) Runs() []Execution {
	runs := []*Execution{r.Execution, r.SideRun}
	if r.Execution != nil {
		runs = append(runs, r.Execution.Stops)
	}
	found := make([]Execution, 0, len(runs))
	for _, run := range runs {
		if run == nil {
			continue
		}
		found = append(found, *run)
	}
	return found
}

func (r ArrowRuntime) Ports() (names []string) {
	for _, run := range r.Runs() {
		names = append(names, run.Ports...)
	}
	slices.Sort(names)
	return slices.Compact(names)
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
