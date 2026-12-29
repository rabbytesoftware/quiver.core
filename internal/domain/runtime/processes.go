package runtime

import "slices"

type Processes []Process

func (p Processes) With(
	more ...Process,
) Processes {
	all := slices.Clone(p)
	for _, process := range more {
		all = append(all.without(process), process)
	}
	return all
}

func (p Processes) without(
	known Process,
) Processes {
	return slices.DeleteFunc(slices.Clone(p), func(
		process Process,
	) bool {
		return process.ProcessID == known.ProcessID
	})
}
