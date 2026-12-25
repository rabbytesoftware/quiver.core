package graph

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) DiffDeps(
	current *domain.Arrow,
	next *domain.Arrow,
) models.DepDiff {
	before := g.Declared(current)
	after := g.Declared(next)
	added := without(after, before)
	removed := without(before, after)
	return models.DepDiff{Added: added, Removed: removed, Constrained: changedSelectors(removed, added)}
}

func without(
	names []domain.Namespace,
	others []domain.Namespace,
) []domain.Namespace {
	return slices.DeleteFunc(slices.Clone(names), func(name domain.Namespace) bool {
		return slices.Contains(others, name)
	})
}

func changedSelectors(
	removed []domain.Namespace,
	added []domain.Namespace,
) []models.ConstrainedDep {
	unpaired := slices.Clone(added)
	changed := make([]models.ConstrainedDep, 0, len(removed))
	for _, old := range removed {
		i := indexOfRepository(unpaired, old)
		if i < 0 {
			continue
		}
		changed = append(changed, models.ConstrainedDep{
			Namespace:     old.BareNamespace(),
			OldConstraint: old.Ref(),
			NewConstraint: unpaired[i].Ref(),
		})
		unpaired = slices.Delete(unpaired, i, i+1)
	}
	return changed
}

func indexOfRepository(
	names []domain.Namespace,
	name domain.Namespace,
) int {
	return slices.IndexFunc(names, func(other domain.Namespace) bool {
		return other.BareNamespace() == name.BareNamespace()
	})
}
