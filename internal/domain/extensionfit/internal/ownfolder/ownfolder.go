package ownfolder

import (
	"regexp"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	fullPath    = `^(?:/|[A-Za-z]:)`
	placeholder = "x"
)

func IsInside(
	path string,
	filledIn []string,
) bool {
	below := belowFolder(strings.ReplaceAll(path, `\`, "/"))
	isFull, err := regexp.MatchString(fullPath, below)
	if err != nil || isFull {
		return false
	}
	hasOtherNames := strings.Contains(withoutNames(below, filledIn), "${")
	climbs := slices.ContainsFunc(strings.Split(below, "/"), isFolderAbove)
	return !hasOtherNames && !climbs
}

func belowFolder(
	path string,
) string {
	for _, folder := range []string{domain.VarInstallPath, domain.VarWorkdir} {
		rest, named := strings.CutPrefix(path, "${"+folder+"}")
		isFolder := rest == "" || strings.HasPrefix(rest, "/")
		if named && isFolder {
			return "." + rest
		}
	}
	return path
}

func withoutNames(
	path string,
	names []string,
) string {
	for _, name := range names {
		path = strings.ReplaceAll(path, "${"+name+"}", placeholder)
	}
	return path
}

func isFolderAbove(
	part string,
) bool {
	return strings.HasPrefix(part, "..") && strings.Trim(part, ". ") == ""
}
