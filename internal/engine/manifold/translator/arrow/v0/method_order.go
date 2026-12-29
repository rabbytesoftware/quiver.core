package v0

import "slices"

func mergeMethodOrder(
	parent []string,
	child []string,
) []string {
	added := slices.DeleteFunc(slices.Clone(child), func(name string) bool {
		return slices.Contains(parent, name)
	})
	return slices.Concat(parent, added)
}
