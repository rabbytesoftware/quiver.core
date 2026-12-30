package note

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const mode = 0o600

type Note struct {
	File        string   `json:"file"`
	ExecutionID string   `json:"execution_id,omitempty"`
	Start       int64    `json:"start"`
	Freed       int64    `json:"freed"`
	Secrets     []string `json:"secrets"`
}

func Load(
	path string,
) (Note, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return Note{}, fmt.Errorf("output note: %w", err)
	}
	var note Note
	if err := json.Unmarshal(raw, &note); err != nil {
		return Note{}, fmt.Errorf("output note: %w", err)
	}
	return note, nil
}

func Save(
	path string,
	note Note,
) error {
	raw, err := json.Marshal(note)
	if err != nil {
		return fmt.Errorf("output note: %w", err)
	}
	written := path + ".new"
	if err := os.WriteFile(written, raw, mode); err != nil {
		return fmt.Errorf("output note: %w", err)
	}
	if err := os.Rename(written, path); err != nil {
		return fmt.Errorf("output note: %w", err)
	}
	return nil
}
