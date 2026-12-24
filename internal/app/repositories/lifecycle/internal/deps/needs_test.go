package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestNeeds_AreTheRowsAnArrowNeeds(
	t *testing.T,
) {
	tests := map[string]struct {
		planErr error
		want    []domain.Namespace
	}{
		"known":     {nil, []domain.Namespace{"a/library@stable", "a/new@v1"}},
		"not known": {assert.AnError, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			graph := &mocks.MockGraph{ResolveFn: planning(models.Plan{{Namespace: "a/library"}, {Namespace: "a/new@v1"}}, tc.planErr)}
			arrow := &mocks.MockArrow{ResolveCataloguedFn: catalogued}

			needs, err := newUC(arrow, &mocks.MockRuntime{}, graph).deps.Needs(t.Context(), "a/app@v1")

			require.ErrorIs(t, err, tc.planErr)
			assert.Equal(t, tc.want, needs)
		})
	}
}

func TestNeeds_ACatalogThatCannotBeRead_IsAnError(
	t *testing.T,
) {
	graph := &mocks.MockGraph{ResolveFn: planning(models.Plan{{Namespace: "a/library"}}, nil)}
	arrow := &mocks.MockArrow{ResolveCataloguedFn: failing[domain.Namespace]}

	needs, err := newUC(arrow, &mocks.MockRuntime{}, graph).deps.Needs(t.Context(), "a/app@v1")

	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, needs)
}

func catalogued(
	_ context.Context,
	declared domain.Namespace,
) (domain.Namespace, error) {
	if declared == "a/library" {
		return "a/library@stable", nil
	}
	return "", apperrors.ErrNotFound
}

func planning(
	plan models.Plan,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (models.Plan, error) {
		return plan, err
	}
}
