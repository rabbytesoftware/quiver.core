package runtime

import "cmp"

type Process struct {
	ProcessID
	Family
	HasInterface bool `json:"hasInterface,omitempty"`
}

func (p Process) FirstOne() ProcessID {
	return cmp.Or(p.First, p.ProcessID)
}
