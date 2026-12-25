package cleanup

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func names(
	target domain.Target,
	dependency domain.Namespace,
) bool {
	isIt := func(edge domain.DependencyEdge) bool {
		return edge.Namespace.BareNamespace() == dependency.BareNamespace()
	}
	return slices.ContainsFunc(target.Tools, isIt) || slices.ContainsFunc(target.Services, isIt)
}
