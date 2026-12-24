package runtime

import (
	"cmp"
	"slices"
)

type Family struct {
	ProcessID
	Group     int         `json:"group,omitempty"`
	First     ProcessID   `json:"first,omitzero"`
	Own       []string    `json:"own,omitempty"`
	IsBrowser bool        `json:"isBrowser,omitempty"`
	Spared    []ProcessID `json:"spared,omitempty"`
}

func (f Family) FirstOne() ProcessID {
	return cmp.Or(f.First, f.ProcessID)
}

func (f Family) Known() []ProcessID {
	known := append([]ProcessID{f.FirstOne(), f.ProcessID}, f.Spared...)
	return slices.DeleteFunc(slices.Compact(known), func(
		process ProcessID,
	) bool {
		return !process.IsIdentified()
	})
}
