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
	Version    int                        `json:"version"`
	Revision   int                        `json:"revision"`
	NestedKept bool                       `json:"nested_kept"`
	Folders    map[domain.Namespace]Entry `json:"folders"`
}

func encode(
	folders Folders,
	revision int,
) ([]byte, error) {
	if err := check(folders.Rows); err != nil {
		return nil, err
	}
	return json.MarshalIndent(contents{
		Version:    formatVersion,
		Revision:   revision,
		NestedKept: folders.NestedKept,
		Folders:    folders.Rows,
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
	return read, check(read.Folders)
}

func check(
	entries map[domain.Namespace]Entry,
) error {
	owners := make(map[string]domain.Namespace, len(entries))
	for ns, entry := range entries {
		if !IsArrowFolder(entry.Folder) || !strings.Contains(entry.Folder, "@") {
			return fmt.Errorf("the folder %q of %s is not the folder of one arrow", entry.Folder, ns)
		}
		name := strings.ToLower(entry.Folder)
		if other, taken := owners[name]; taken {
			return fmt.Errorf("%s and %s name the same folder %q", ns, other, entry.Folder)
		}
		owners[name] = ns
	}
	return nil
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

func isRecord(
	name string,
) bool {
	lower := strings.ToLower(name)
	return lower == filename || strings.HasPrefix(lower, filename+".")
}
