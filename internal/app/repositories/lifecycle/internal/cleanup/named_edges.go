package cleanup

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func names(
	arrow *domain.Arrow,
	dependency domain.Namespace,
) bool {
	isIt := func(edge domain.DependencyEdge) bool {
		return edge.Namespace.BareNamespace() == dependency.BareNamespace()
	}
	for _, target := range arrow.Targets {
		if slices.ContainsFunc(target.Tools, isIt) || slices.ContainsFunc(target.Services, isIt) {
			return true
		}
	}
	return false
}
