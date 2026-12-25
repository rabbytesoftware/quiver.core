package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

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

func (p *Processes) UnmarshalJSON(
	data []byte,
) error {
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return json.Unmarshal(data, (*[]Process)(p))
	}
	var only Process
	if err := json.Unmarshal(data, &only); err != nil {
		return fmt.Errorf("one process: %w", err)
	}
	*p = Processes{only}
	return nil
}
