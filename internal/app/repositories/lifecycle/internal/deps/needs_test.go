package deps

import (
	"context"
	"slices"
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
	edges := map[domain.Namespace][]domain.Namespace{
		"a/app@v1":         {"a/library", "a/new@v1"},
		"a/library@stable": {"a/deep@v1", "a/new@v1"},
		"a/deep@v1":        {"a/library"},
	}
	graph := &mocks.MockGraph{ResolveFn: planning(nil, assert.AnError)}
	graph.StoredNeedsFn = func(
		_ context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error) {
		return slices.Clone(edges[ns]), nil
	}
	arrow := &mocks.MockArrow{ResolveCataloguedFn: catalogued}

	needs, err := newUC(arrow, &mocks.MockRuntime{}, graph).deps.Needs(t.Context(), "a/app@v1")

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"a/library@stable", "a/new@v1", "a/deep@v1"}, needs)
}

func TestNeeds_WhatCannotBeRead_IsAnError(
	t *testing.T,
) {
	one := func(context.Context, domain.Namespace) ([]domain.Namespace, error) {
		return []domain.Namespace{"a/library"}, nil
	}
	tests := map[string]struct {
		stored func(
			ctx context.Context,
			ns domain.Namespace,
		) ([]domain.Namespace, error)
		catalogued func(
			ctx context.Context,
			ns domain.Namespace,
		) (domain.Namespace, error)
	}{
		"the edges":   {failing[[]domain.Namespace], catalogued},
		"the catalog": {one, failing[domain.Namespace]},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			graph := &mocks.MockGraph{MockStoredNeeds: mocks.MockStoredNeeds{StoredNeedsFn: tc.stored}}
			arrow := &mocks.MockArrow{ResolveCataloguedFn: tc.catalogued}

			_, err := newUC(arrow, &mocks.MockRuntime{}, graph).deps.Needs(t.Context(), "a/app@v1")

			require.ErrorIs(t, err, assert.AnError)
		})
	}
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

func TestIsCatalogued(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		declared domain.Namespace
		exists   bool
		err      error
		want     bool
	}{
		{name: "in the catalog", declared: "github.com/u/dep@v1", exists: true, want: true},
		{name: "not in the catalog", declared: "github.com/u/dep@v1"},
		{name: "without a version it is no row yet", declared: "github.com/u/dep", exists: true},
		{name: "the catalog cannot be read", declared: "github.com/u/dep@v1", err: assert.AnError},
	}
	catalogOf := func(exists bool, err error) *mocks.MockArrow {
		return &mocks.MockArrow{ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return exists, err }}
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := isCatalogued(t.Context(), catalogOf(tc.exists, tc.err), tc.declared)

			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}
