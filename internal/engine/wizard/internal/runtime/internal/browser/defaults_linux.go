//go:build linux

package browser

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	pages        = "x-scheme-handler/http"
	defaultsList = "mimeapps.list"
	knownList    = "mimeinfo.cache"
	defaultsPart = "Default Applications"
	knownPart    = "MIME Cache"
	applications = "applications"
)

func defaultFile() (string, bool) {
	data := foldersOf("XDG_DATA_HOME", ".local/share", "XDG_DATA_DIRS", "/usr/local/share:/usr/share")
	for i, folder := range data {
		data[i] = filepath.Join(folder, applications)
	}
	config := foldersOf("XDG_CONFIG_HOME", ".config", "XDG_CONFIG_DIRS", "/etc/xdg")

	for _, folder := range slices.Concat(config, data) {
		if file, isFound := firstListed(folder, data); isFound {
			return file, true
		}
	}
	return onlyKnown(data)
}

func foldersOf(
	homeVariable string,
	home string,
	othersVariable string,
	others string,
) []string {
	first := os.Getenv(homeVariable)
	if user, err := os.UserHomeDir(); first == "" && err == nil {
		first = filepath.Join(user, home)
	}
	if set := os.Getenv(othersVariable); set != "" {
		others = set
	}
	return slices.DeleteFunc(append([]string{first}, filepath.SplitList(others)...), func(
		folder string,
	) bool {
		return !filepath.IsAbs(folder)
	})
}

func firstListed(
	folder string,
	data []string,
) (string, bool) {
	for _, name := range listNames() {
		files := filesOf(filepath.Join(folder, name), defaultsPart, data)
		if len(files) > 0 {
			return files[0], true
		}
	}
	return "", false
}

func listNames() []string {
	var names []string
	for _, desktop := range strings.FieldsFunc(os.Getenv("XDG_CURRENT_DESKTOP"), isColon) {
		names = append(names, strings.ToLower(desktop)+"-"+defaultsList)
	}
	return append(names, defaultsList)
}

func isColon(
	r rune,
) bool {
	return r == ':'
}

func onlyKnown(
	data []string,
) (string, bool) {
	var files []string
	for _, folder := range data {
		files = append(files, filesOf(filepath.Join(folder, knownList), knownPart, data)...)
	}
	slices.Sort(files)
	files = slices.Compact(files)
	if len(files) != 1 {
		return "", false
	}
	return files[0], true
}

func filesOf(
	list string,
	part string,
	data []string,
) []string {
	var files []string
	for _, id := range strings.Split(readKeyFile(list, part)[pages], ";") {
		files = append(files, fileOf(strings.TrimSpace(id), data))
	}
	return slices.DeleteFunc(files, isMissing)
}

func fileOf(
	id string,
	data []string,
) string {
	if id == "" || filepath.Base(id) != id {
		return ""
	}
	for _, folder := range data {
		file := filepath.Join(folder, id)
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			return file
		}
	}
	return ""
}

func isMissing(
	file string,
) bool {
	return file == ""
}
