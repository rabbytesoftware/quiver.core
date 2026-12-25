package validation_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/validation"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

func TestValidation_ValidManifest_SplitsThePlatforms(
	t *testing.T,
) {
	result := validation.Validation(&domain.Arrow{
		Targets: map[domain.OS]domain.Target{domain.OSDarwinARM64: {}},
	}, nil)

	assert.True(t, result.Valid)
	assert.Empty(t, result.Errors)
	assert.Equal(t, []domain.OS{domain.OSDarwinARM64}, result.SupportedPlatforms)
	assert.Len(t, result.UnsupportedPlatforms, len(domain.AllOS())-1)
	assert.NotContains(t, result.UnsupportedPlatforms, domain.OSDarwinARM64)
}

func TestValidation_InvalidManifest_ListsWhatIsWrong(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want []models.ValidationError
	}{
		{
			name: "it cannot be parsed",
			err:  errors.New("bad manifest"),
			want: []models.ValidationError{{Rule: "parse_error", Message: "bad manifest"}},
		},
		{
			name: "it breaks a rule",
			err: ruleset.RuleErrors{
				{Field: "targets", Rule: "missing_lifecycle", Message: "no install step"},
			},
			want: []models.ValidationError{
				{Field: "targets", Rule: "missing_lifecycle", Message: "no install step"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := validation.Validation(nil, tc.err)

			assert.False(t, result.Valid)
			assert.Equal(t, tc.want, result.Errors)
			assert.Equal(t, []domain.OS{}, result.SupportedPlatforms)
			assert.Equal(t, []domain.OS{}, result.UnsupportedPlatforms)
		})
	}
}
