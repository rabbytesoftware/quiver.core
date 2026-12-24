package assembler

import (
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const shellOperators = ":=?#%+"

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

func (r run) knows(
	name string,
) bool {
	isPort := slices.ContainsFunc(r.arrow.Netbridge, func(port netbridge.PortDef) bool { return port.Name == name })
	isVariable := slices.ContainsFunc(r.arrow.Variables, func(declared domain.Variable) bool { return declared.Name == name })
	return domain.IsReservedVariable(name) || isPort || isVariable || isOfAnotherArrow(name)
}

func isOfAnotherArrow(
	name string,
) bool {
	ns := domain.Namespace(name[:max(strings.LastIndex(name, "."), 0)])
	host := ns.Domain()
	return ns.Validate() == nil && strings.Contains(host, ".") && !strings.ContainsAny(host, shellOperators)
}
