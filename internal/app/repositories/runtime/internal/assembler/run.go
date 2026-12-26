package assembler

import (
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type run struct {
	ns     domain.Namespace
	arrow  *domain.Arrow
	target domain.Target
	method string
	steps  []domainStep.Step

	isPlanned bool
	awaited   []domain.Namespace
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

func (r run) knows(
	name string,
) bool {
	isPort := slices.ContainsFunc(r.arrow.Netbridge, func(port netbridge.PortDef) bool { return port.Name == name })
	return isPort || domain.IsReservedVariable(name) || r.isOfDependency(name)
}

func (r run) isOfDependency(
	name string,
) bool {
	return slices.ContainsFunc(slices.Concat(r.target.Tools, r.target.Services), func(edge domain.DependencyEdge) bool {
		isIts := strings.HasPrefix(name, edge.Namespace.BareNamespace().String()+".")
		return isIts && !slices.Contains(r.awaited, edge.Namespace)
	})
}
