package order

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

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
			got, err := IsCatalogued(t.Context(), catalogOf(tc.exists, tc.err), tc.declared)

			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func answering(
	row domain.Namespace,
	err error,
) *mocks.MockArrow {
	return &mocks.MockArrow{ResolveCataloguedFn: func(
		context.Context,
		domain.Namespace,
	) (domain.Namespace, error) {
		return row, err
	}}
}

func TestCatalogued(
	t *testing.T,
) {
	tests := map[string]struct {
		row  domain.Namespace
		err  error
		want domain.Namespace
		fail error
	}{
		"in the catalog":             {"a/library@stable", nil, "a/library@stable", nil},
		"not in the catalog":         {"", apperrors.ErrNotFound, "a/library", nil},
		"the catalog cannot be read": {"", assert.AnError, "", assert.AnError},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got, err := Catalogued(t.Context(), answering(tc.row, tc.err), "a/library")

			assert.ErrorIs(t, err, tc.fail)
			assert.Equal(t, tc.want, got)
		})
	}
}
