package extensionrule

import (
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
)

type ForbiddenRule struct{}

func (ForbiddenRule) Name() string {
	return "extension_forbidden"
}

func (ForbiddenRule) Validate(
	manifest *domain.Arrow,
) (errs aerrors.RuleErrors) {
	if manifest.Extends == nil {
		return nil
	}
	for _, platform := range manifest.CompatibleOS() {
		errs = append(errs, forbiddenOn(*manifest, platform)...)
	}
	return withoutRepeats(errs)
}

func forbiddenOn(
	extension domain.Arrow,
	platform domain.OS,
) (errs aerrors.RuleErrors) {
	for _, problem := range extensionfit.NeverAllowed(extension, platform) {
		errs = append(errs, aerrors.RuleError{
			Field:   fieldOf(problem, platform),
			Rule:    problem.Rule,
			Message: messageOf(problem),
		})
	}
	return errs
}

func fieldOf(
	problem extensionfit.Problem,
	platform domain.OS,
) string {
	if problem.Method == "" {
		return "extends"
	}
	field := fmt.Sprintf("targets[%s].%s", platform, problem.Method)
	if problem.Step == nil {
		return field
	}
	return fmt.Sprintf("%s[%d]", field, *problem.Step)
}

func messageOf(
	problem extensionfit.Problem,
) string {
	if problem.Text == "" {
		return "no extension may have this"
	}
	return fmt.Sprintf("no extension may have this: %q", problem.Text)
}

func withoutRepeats(
	errs aerrors.RuleErrors,
) (once aerrors.RuleErrors) {
	for _, err := range errs {
		if slices.Contains(once, err) {
			continue
		}
		once = append(once, err)
	}
	return once
}
