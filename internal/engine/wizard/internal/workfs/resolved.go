package workfs

import "path/filepath"

func Resolved(
	path string,
) string {
	found, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return found
}

func AllResolved(
	paths []string,
) []string {
	if paths == nil {
		return nil
	}
	found := make([]string, 0, len(paths))
	for _, path := range paths {
		found = append(found, Resolved(path))
	}
	return found
}
