package proclist

import (
	"path/filepath"
	"slices"
)

func PlacesOf(
	pid int,
) []string {
	named := append(argumentsOf(pid), folderOf(pid))
	return slices.DeleteFunc(named, func(
		place string,
	) bool {
		return !filepath.IsAbs(place)
	})
}
