package errors

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

func FromExtensionFit(
	extension domain.Namespace,
	problems manifold.RuleErrors,
) error {
	if len(problems) == 0 {
		return nil
	}
	named := make([]map[string]string, len(problems))
	for i, problem := range problems {
		named[i] = map[string]string{"field": problem.Field, "rule": problem.Rule, "message": problem.Message}
	}
	return NewAffectedArrows(ErrExtensionNotAccepted, []domain.Namespace{extension}).With("problems", named)
}
