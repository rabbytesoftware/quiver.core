package extensionrule

import (
	"maps"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
)

const invalidWildcard = "invalid_wildcard"

type WildcardRule struct{}

func (WildcardRule) Name() string {
	return "extension_wildcard"
}

func (WildcardRule) Validate(
	manifest *domain.Arrow,
	_ map[string]models.PrecompiledTarget,
) (errs aerrors.RuleErrors) {
	for _, accepted := range manifest.Extensions {
		errs = append(errs, checkRules(accepted)...)
	}
	return errs
}

func checkRules(
	accepted domain.ExtensionType,
) (errs aerrors.RuleErrors) {
	for _, method := range slices.Sorted(maps.Keys(accepted.Rules)) {
		field := "extensions." + accepted.Key + "." + method
		errs = append(errs, checkTexts(field+".fetch", accepted.Rules[method].Fetch)...)
		errs = append(errs, checkTexts(field+".run", accepted.Rules[method].Run)...)
	}
	return errs
}

func checkTexts(
	field string,
	texts []string,
) (errs aerrors.RuleErrors) {
	for _, text := range texts {
		if text != "" && !strings.Contains(text, "**") {
			continue
		}
		errs = append(errs, aerrors.RuleError{
			Field:   field,
			Rule:    invalidWildcard,
			Message: "a text must not be empty or hold two * in a row",
		})
	}
	return errs
}
