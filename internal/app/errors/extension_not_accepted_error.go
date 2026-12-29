package errors

import (
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

type ExtensionNotAcceptedError struct {
	extension domain.Namespace
	problems  ruleset.RuleErrors
}

func FromExtensionFit(
	extension domain.Namespace,
	problems ruleset.RuleErrors,
) error {
	if len(problems) == 0 {
		return nil
	}
	return &ExtensionNotAcceptedError{extension: extension, problems: problems}
}

func (e *ExtensionNotAcceptedError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ErrExtensionNotAccepted, e.extension, e.problems)
}

func (e *ExtensionNotAcceptedError) Unwrap() error {
	return ErrExtensionNotAccepted
}

func (e *ExtensionNotAcceptedError) Detail() map[string]any {
	problems := make([]map[string]string, len(e.problems))
	for i, problem := range e.problems {
		problems[i] = map[string]string{"field": problem.Field, "rule": problem.Rule, "message": problem.Message}
	}
	return map[string]any{"namespaces": []string{e.extension.String()}, "problems": problems}
}
