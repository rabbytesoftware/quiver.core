package download

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	sealSuffix = ".seal"
	sealMode   = 0o600
)

type seal struct {
	Owner        string   `json:"owner"`
	Size         int64    `json:"size"`
	Modified     int64    `json:"modified"`
	Destinations []string `json:"destinations"`
}

func newSeal(
	owner string,
	info fs.FileInfo,
	destinations []string,
) seal {
	return seal{Owner: owner, Size: info.Size(), Modified: info.ModTime().UnixNano(), Destinations: destinations}
}

func sealAt(
	path string,
) (kept seal, err error) {
	written, err := os.ReadFile(filepath.Clean(path + sealSuffix))
	if err != nil {
		return seal{}, err
	}
	err = json.Unmarshal(written, &kept)
	return kept, err
}

func (s seal) fits(
	owner string,
	info fs.FileInfo,
) bool {
	return s.Owner == owner && s.Size == info.Size() && s.Modified == info.ModTime().UnixNano()
}

func (s seal) writeFor(
	path string,
) error {
	written, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("download: seal a held file: %w", err)
	}
	if err := os.WriteFile(path+sealSuffix, written, sealMode); err != nil {
		return fmt.Errorf("download: seal a held file: %w", err)
	}
	return nil
}
