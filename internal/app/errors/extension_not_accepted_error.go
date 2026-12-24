package errors

import (
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

type ExtensionNotAcceptedError struct {
	extension domain.Namespace
	problems  []extensionfit.Problem
}

func NewExtensionNotAccepted(
	extension domain.Namespace,
	problems []extensionfit.Problem,
) *ExtensionNotAcceptedError {
	return &ExtensionNotAcceptedError{extension: extension, problems: problems}
}

func (e *ExtensionNotAcceptedError) Error() string {
	rules := make([]string, len(e.problems))
	for i, problem := range e.problems {
		rules[i] = problem.Rule
	}
	return fmt.Sprintf("%s: %s: %s", ErrExtensionNotAccepted, e.extension, strings.Join(rules, ", "))
}

func (e *ExtensionNotAcceptedError) Unwrap() error {
	return ErrExtensionNotAccepted
}

func (e *ExtensionNotAcceptedError) Detail() map[string]any {
	return map[string]any{"namespaces": []string{e.extension.String()}, "problems": e.problems}
}
