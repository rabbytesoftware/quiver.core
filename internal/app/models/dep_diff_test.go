package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDepDiff_AChangedSelectorIsLost(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library")
	diff := models.DepDiff{
		Removed:     []domain.DependencyEdge{{Namespace: "github.com/acme/old", Constraint: "v3.*"}},
		Constrained: []models.ConstrainedDep{{Namespace: library, OldConstraint: "v1.*", NewConstraint: "v2.*"}, {Namespace: library, NewConstraint: "stable"}},
	}

	assert.Equal(t, []domain.Namespace{"github.com/acme/old@v3.*", library + "@v1.*", library}, diff.Lost())
	assert.Empty(t, models.DepDiff{}.Lost())
}

func TestDepDiff_AChangedSelectorIsGained(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library")
	diff := models.DepDiff{
		Added:       []domain.DependencyEdge{{Namespace: "github.com/acme/new", Constraint: "v3.*"}},
		Constrained: []models.ConstrainedDep{{Namespace: library, OldConstraint: "v1.*", NewConstraint: "v2.*"}, {Namespace: library, OldConstraint: "stable"}},
	}

	assert.Equal(t, []domain.Namespace{"github.com/acme/new@v3.*", library + "@v2.*", library}, diff.Gained())
	assert.Empty(t, models.DepDiff{}.Gained())
}
