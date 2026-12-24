package assembler

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type run struct {
	ns     domain.Namespace
	arrow  *domain.Arrow
	target domain.Target
	method string
	steps  []domainStep.Step

	isPlanned bool
}

func (r run) leaves() bool {
	return r.method == domain.MethodStop || r.method == domain.MethodUninstall
}

func (r run) written() []domainStep.Step {
	return slices.DeleteFunc(slices.Clone(r.steps), isAddedByCore)
}

func isAddedByCore(
	step domainStep.Step,
) bool {
	return step.Type() == domainStep.StepTypeDependencies
}
