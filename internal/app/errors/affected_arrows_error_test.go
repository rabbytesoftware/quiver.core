package errors_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestAffectedArrowsError(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		arrows     []domain.Namespace
		wantText   string
		wantDetail map[string]any
	}{
		{
			"names every arrow",
			[]domain.Namespace{"github.com/acme/site@stable", "github.com/acme/shop@stable"},
			"other arrows depend on this arrow: github.com/acme/site@stable, github.com/acme/shop@stable",
			map[string]any{"namespaces": []string{"github.com/acme/site@stable", "github.com/acme/shop@stable"}},
		},
		{
			"no arrows is an empty list",
			nil,
			"other arrows depend on this arrow: ",
			map[string]any{"namespaces": []string{}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, tc.arrows)

			assert.ErrorIs(t, err, apperrors.ErrDependentsExist)
			assert.Equal(t, tc.wantText, err.Error())
			assert.Equal(t, tc.wantDetail, err.Detail())
		})
	}
}
