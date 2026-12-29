package extensionshape

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
)

const (
	invalidExtends  = "invalid_extends"
	invalidType     = "invalid_extension_type"
	invalidWildcard = "invalid_wildcard"
	foreignValue    = "foreign_value"
)

var valueOfAnotherArrow = regexp.MustCompile(`\$\{[^}]*/[^}]*\}`)

func ExtensionShape(
	manifest *domain.Arrow,
) aerrors.RuleErrors {
	errs := checkExtends(manifest.Extends)
	for _, accepted := range manifest.Extensions {
		errs = append(errs, checkNames(accepted)...)
		errs = append(errs, checkRules(accepted)...)
	}
	return errs
}

func checkExtends(
	extends *domain.Extends,
) aerrors.RuleErrors {
	if extends == nil {
		return nil
	}
	var errs aerrors.RuleErrors
	if extends.Arrow.Validate() != nil || strings.ContainsAny(extends.Arrow.String(), "*@") {
		errs = append(errs, aerrors.RuleError{
			Field:   "extends.arrow",
			Rule:    invalidExtends,
			Message: "arrow must be one exact namespace without a version",
		})
	}
	if extends.Type == "" {
		errs = append(errs, aerrors.RuleError{
			Field:   "extends.type",
			Rule:    invalidExtends,
			Message: "type must name a type of the arrow it extends",
		})
	}
	return errs
}

func checkNames(
	accepted domain.ExtensionType,
) aerrors.RuleErrors {
	field := "extensions." + accepted.Key
	return slices.Concat(
		checkWritten(field, accepted.Key, "a type needs a name"),
		checkWritten(field+".label", accepted.Label, "label must not be empty"),
		checkWritten(field+".plural", accepted.Plural, "plural must not be empty"),
	)
}

func checkWritten(
	field string,
	text string,
	message string,
) aerrors.RuleErrors {
	if text != "" {
		return nil
	}
	return aerrors.RuleErrors{{Field: field, Rule: invalidType, Message: message}}
}

func checkRules(
	accepted domain.ExtensionType,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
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
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	for _, text := range texts {
		errs = append(errs, checkText(field, text)...)
	}
	return errs
}

func checkText(
	field string,
	text string,
) aerrors.RuleErrors {
	if text == "" || strings.Contains(text, "**") {
		return aerrors.RuleErrors{{Field: field, Rule: invalidWildcard, Message: "a text must not be empty or hold two * in a row"}}
	}
	if valueOfAnotherArrow.MatchString(text) {
		return aerrors.RuleErrors{{Field: field, Rule: foreignValue, Message: "a text must not name a value of another arrow"}}
	}
	return nil
}
