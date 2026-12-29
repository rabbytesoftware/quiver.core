package v0

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func mergeMethodOrder(
	parent []string,
	child []string,
) []string {
	added := slices.DeleteFunc(slices.Clone(child), func(name string) bool {
		return slices.Contains(parent, name)
	})
	return slices.Concat(parent, added)
}

func mergeMethods(
	parent map[string]domain.Method,
	child map[string]domain.Method,
) map[string]domain.Method {
	if len(parent) == 0 && len(child) == 0 {
		return nil
	}
	result := make(map[string]domain.Method, len(parent)+len(child))
	for k, v := range parent {
		result[k] = v
	}
	for k, v := range child {
		result[k] = v
	}
	return result
}
