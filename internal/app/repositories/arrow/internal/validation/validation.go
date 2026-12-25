package validation

import (
	"errors"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

func Validation(
	arrow *domain.Arrow,
	err error,
) *models.ValidationResult {
	if err != nil {
		return invalid(err)
	}
	return valid(arrow)
}

func valid(
	m *domain.Arrow,
) *models.ValidationResult {
	supported := make([]domain.OS, 0, len(m.Targets))
	for os := range m.Targets {
		supported = append(supported, os)
	}
	return &models.ValidationResult{
		Valid:              true,
		SupportedPlatforms: supported,
		UnsupportedPlatforms: slices.DeleteFunc(domain.AllOS(), func(os domain.OS) bool {
			_, declared := m.Targets[os]
			return declared
		}),
	}
}

func invalid(
	err error,
) *models.ValidationResult {
	var ruleErrs ruleset.RuleErrors
	if errors.As(err, &ruleErrs) {
		return refused(brokenRules(ruleErrs))
	}
	return refused([]models.ValidationError{{
		Rule:    "parse_error",
		Message: err.Error(),
	}})
}

func brokenRules(
	ruleErrs ruleset.RuleErrors,
) []models.ValidationError {
	errs := make([]models.ValidationError, len(ruleErrs))
	for i, ruleErr := range ruleErrs {
		errs[i] = models.ValidationError{
			Field:   ruleErr.Field,
			Rule:    ruleErr.Rule,
			Message: ruleErr.Message,
		}
	}
	return errs
}

func refused(
	errs []models.ValidationError,
) *models.ValidationResult {
	return &models.ValidationResult{
		Valid:                false,
		Errors:               errs,
		SupportedPlatforms:   []domain.OS{},
		UnsupportedPlatforms: []domain.OS{},
	}
}
