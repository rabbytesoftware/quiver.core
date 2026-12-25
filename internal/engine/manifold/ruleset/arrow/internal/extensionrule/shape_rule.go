package extensionrule

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
)

const (
	invalidExtends       = "invalid_extends"
	invalidExtensionType = "invalid_extension_type"
)

type ShapeRule struct{}

func (ShapeRule) Name() string {
	return "extension_shape"
}

func (ShapeRule) Validate(
	manifest *domain.Arrow,
	_ map[string]models.PrecompiledTarget,
) aerrors.RuleErrors {
	errs := checkExtends(manifest.Extends)
	for _, accepted := range manifest.Extensions {
		errs = append(errs, checkType(accepted)...)
	}
	return errs
}

func checkExtends(
	extends *domain.Extends,
) (errs aerrors.RuleErrors) {
	if extends == nil {
		return nil
	}
	if !extends.NamesOneArrow() {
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

func checkType(
	accepted domain.ExtensionType,
) (errs aerrors.RuleErrors) {
	field := "extensions." + accepted.Key
	if accepted.Key == "" {
		errs = append(errs, typeError(field, "a type needs a name"))
	}
	if accepted.Label == "" {
		errs = append(errs, typeError(field+".label", "label must not be empty"))
	}
	if accepted.Plural == "" {
		errs = append(errs, typeError(field+".plural", "plural must not be empty"))
	}
	if _, listed := accepted.Rules[domain.RuleInstall]; !listed {
		errs = append(errs, typeError(field+".install", "install must be listed"))
	}
	if slices.ContainsFunc(accepted.Allow, isUnknown) {
		errs = append(errs, typeError(field+".allow", "allow takes ports and dependencies"))
	}
	return errs
}

func isUnknown(
	allowed allowance.Allowance,
) bool {
	return !allowed.IsValid()
}

func typeError(
	field string,
	message string,
) aerrors.RuleError {
	return aerrors.RuleError{Field: field, Rule: invalidExtensionType, Message: message}
}
