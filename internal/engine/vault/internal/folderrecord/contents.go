package folderrecord

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	formatVersion    = 1
	shallowestFolder = 3
)

type contents struct {
	Version  int                        `json:"version"`
	Revision int                        `json:"revision"`
	Folders  map[domain.Namespace]Entry `json:"folders"`
	Removals []Removal                  `json:"removals,omitempty"`
}

func encode(
	folders Folders,
	revision int,
) ([]byte, error) {
	if err := check(folders.Rows, folders.Removals); err != nil {
		return nil, err
	}
	return json.MarshalIndent(contents{
		Version:  formatVersion,
		Revision: revision,
		Folders:  folders.Rows,
		Removals: folders.Removals,
	}, "", "  ")
}

func decode(
	data []byte,
) (contents, error) {
	read := contents{}
	if err := json.Unmarshal(data, &read); err != nil {
		return contents{}, err
	}
	if read.Version != formatVersion {
		return contents{}, fmt.Errorf("its format is %d, and this build knows only %d", read.Version, formatVersion)
	}
	if read.Folders == nil {
		return contents{}, errors.New("it holds no list of folders")
	}
	return read, check(read.Folders, read.Removals)
}

func check(
	entries map[domain.Namespace]Entry,
	removals []Removal,
) error {
	owners := make(map[string]domain.Namespace, len(entries)+len(removals))
	for ns, entry := range entries {
		if !IsVersionFolder(entry.Folder) {
			return notOneArrow(ns, entry.Folder)
		}
		if err := own(owners, ns, entry.Folder); err != nil {
			return err
		}
	}
	for _, removal := range removals {
		if err := own(owners, removal.Row, removal.Folder); err != nil {
			return err
		}
	}
	return nil
}

func own(
	owners map[string]domain.Namespace,
	ns domain.Namespace,
	folder string,
) error {
	if !IsArrowFolder(folder) {
		return notOneArrow(ns, folder)
	}
	name := strings.ToLower(folder)
	if other, isTaken := owners[name]; isTaken {
		return fmt.Errorf("%s and %s name the same folder %q", ns, other, folder)
	}
	owners[name] = ns
	return nil
}

func notOneArrow(
	ns domain.Namespace,
	folder string,
) error {
	return fmt.Errorf("the folder %q of %s is not the folder of one arrow", folder, ns)
}

func IsArrowFolder(
	folder string,
) bool {
	names := strings.Split(folder, "/")
	return path.Clean(filepath.ToSlash(folder)) == folder &&
		filepath.IsLocal(filepath.FromSlash(folder)) &&
		len(names) >= shallowestFolder &&
		!isRecord(names[0])
}

func IsVersionFolder(
	folder string,
) bool {
	return strings.Contains(folder, "@")
}

func isRecord(
	name string,
) bool {
	lower := strings.ToLower(name)
	return lower == filename || strings.HasPrefix(lower, filename+".")
}
