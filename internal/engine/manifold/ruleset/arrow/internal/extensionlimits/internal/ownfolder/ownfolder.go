package ownfolder

import (
	"regexp"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

var fullPath = regexp.MustCompile(`^(?:/|[A-Za-z]:)`)

func IsInside(
	path string,
	filledIn []string,
) bool {
	below := belowFolder(strings.ReplaceAll(path, `\`, "/"))
	for _, name := range filledIn {
		below = strings.ReplaceAll(below, "${"+name+"}", "x")
	}
	hasOtherNames := strings.Contains(below, "${")
	climbs := slices.ContainsFunc(strings.Split(below, "/"), isFolderAbove)
	return !fullPath.MatchString(below) && !hasOtherNames && !climbs
}

func belowFolder(
	path string,
) string {
	for _, folder := range []string{domain.VarInstallPath, domain.VarWorkdir} {
		rest, named := strings.CutPrefix(path, "${"+folder+"}")
		if named && (rest == "" || rest[0] == '/') {
			return "." + rest
		}
	}
	return path
}

func isFolderAbove(
	part string,
) bool {
	return strings.HasPrefix(part, "..") && strings.Trim(part, ". ") == ""
}
