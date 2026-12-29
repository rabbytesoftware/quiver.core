package runtime

import (
	"cmp"
)

type Family struct {
	ProcessID
	Group int       `json:"group,omitempty"`
	First ProcessID `json:"first,omitzero"`
}

func (f Family) FirstOne() ProcessID {
	return cmp.Or(f.First, f.ProcessID)
}
