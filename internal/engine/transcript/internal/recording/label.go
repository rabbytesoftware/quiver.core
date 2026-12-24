package recording

import (
	"encoding/json"
	"fmt"
	"os"
)

type label struct {
	Run     string `json:"run"`
	Dropped bool   `json:"dropped"`
}

func readLabel(
	root *os.Root,
	name string,
) (l label, err error) {
	raw, err := root.ReadFile(name)
	if err != nil {
		return label{}, fmt.Errorf("recording: label: %w", err)
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return label{}, fmt.Errorf("recording: label: %w", err)
	}
	return l, nil
}

func (l label) write(
	root *os.Root,
	name string,
) error {
	raw, err := json.Marshal(l)
	if err == nil {
		err = root.WriteFile(name, raw, 0o600)
	}
	if err != nil {
		return fmt.Errorf("recording: label: %w", err)
	}
	return nil
}
