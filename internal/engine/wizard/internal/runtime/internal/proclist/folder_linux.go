//go:build linux

package proclist

import (
	"os"
	"path/filepath"
	"strconv"
)

func FolderOf(
	pid int,
) string {
	folder, err := os.Readlink(filepath.Join(procFolder, strconv.Itoa(pid), "cwd"))
	if err != nil {
		return ""
	}
	return folder
}
