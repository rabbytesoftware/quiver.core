//go:build linux

package proclist

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func folderOf(
	pid int,
) string {
	folder, err := os.Readlink(filepath.Join(procFolder, strconv.Itoa(pid), "cwd"))
	if err != nil {
		return ""
	}
	return folder
}

func argumentsOf(
	pid int,
) []string {
	line, err := os.ReadFile(filepath.Join(procFolder, strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return nil
	}
	return strings.Split(string(line), "\x00")
}
