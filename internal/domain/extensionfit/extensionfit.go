package extensionfit

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/ownfolder"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/plainname"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/wildcard"
)

const methodPreinstalled = "preinstalled"

func ExtensionFit(
	parent domain.Arrow,
	extension domain.Arrow,
	platform domain.OS,
) (problems []Problem) {
	problems = NeverAllowed(extension, platform)
	extendsParent := extension.Extends != nil && extension.Extends.Arrow == parent.Namespace.BareNamespace()
	if !extendsParent {
		problems = append(problems, Problem{Rule: RuleOtherParent})
	}
	accepted, isKnown := typeOf(parent, extension)
	if !isKnown {
		return append(problems, Problem{Rule: RuleUnknownType})
	}
	target := extension.Targets[platform]
	problems = append(problems, notAllowedByType(extension, target, accepted)...)
	return append(problems, unlistedInMethods(extension, target, platform, accepted)...)
}

func NeverAllowed(
	extension domain.Arrow,
	platform domain.OS,
) []Problem {
	target := extension.Targets[platform]
	return append(neverInArrow(extension, target), neverInMethods(extension, target, platform)...)
}

func typeOf(
	parent domain.Arrow,
	extension domain.Arrow,
) (accepted domain.ExtensionType, isKnown bool) {
	if extension.Extends == nil {
		return domain.ExtensionType{}, false
	}
	accepted, isKnown = parent.ExtensionType(extension.Extends.Type)
	return accepted, isKnown
}

func neverInArrow(
	extension domain.Arrow,
	target domain.Target,
) (problems []Problem) {
	if len(extension.Variables) > 0 {
		problems = append(problems, Problem{Rule: RuleVariablesNotAllowed})
	}
	if len(extension.Extensions) > 0 {
		problems = append(problems, Problem{Rule: RuleExtensionsNotAllowed})
	}
	if !hasPlainPorts(extension) {
		problems = append(problems, Problem{Rule: RulePortsNotAllowed})
	}
	if !target.Expose.IsEmpty() {
		problems = append(problems, Problem{Rule: RuleExposeNotAllowed})
	}
	if len(target.Lifecycle.Preinstalled) > 0 {
		problems = append(problems, Problem{Rule: RuleMethodNotAllowed, Method: methodPreinstalled})
	}
	return problems
}

func notAllowedByType(
	extension domain.Arrow,
	target domain.Target,
	accepted domain.ExtensionType,
) (problems []Problem) {
	hasDependencies := len(target.Tools)+len(target.Services) > 0
	hasPorts := len(extension.Netbridge) > 0 && hasPlainPorts(extension)
	if hasPorts && !accepted.Allows(allowance.Ports) {
		problems = append(problems, Problem{Rule: RulePortsNotAllowed})
	}
	if hasDependencies && !accepted.Allows(allowance.Dependencies) {
		problems = append(problems, Problem{Rule: RuleDependenciesNotAllowed})
	}
	return problems
}

func neverInMethods(
	extension domain.Arrow,
	target domain.Target,
	platform domain.OS,
) (problems []Problem) {
	ports := plainPorts(extension)
	for _, m := range methodsOf(target) {
		problems = append(problems, neverInMethod(m, platform, ports)...)
	}
	return problems
}

func neverInMethod(
	m method,
	platform domain.OS,
	ports []string,
) (problems []Problem) {
	for i, s := range m.steps {
		found := neverAllowed(s.Resolve(platform.String()), isInsideFolder(ports))
		problems = append(problems, located(found, m.name, i)...)
	}
	return problems
}

func unlistedInMethods(
	extension domain.Arrow,
	target domain.Target,
	platform domain.OS,
	accepted domain.ExtensionType,
) (problems []Problem) {
	ports := plainPorts(extension)
	for _, m := range methodsOf(target) {
		problems = append(problems, unlistedInMethod(m, accepted, platform, ports)...)
	}
	return problems
}

func unlistedInMethod(
	m method,
	accepted domain.ExtensionType,
	platform domain.OS,
	ports []string,
) (problems []Problem) {
	rule, listed := accepted.RuleFor(m.rule)
	if !listed {
		return []Problem{{Rule: RuleMethodNotAllowed, Method: m.name}}
	}
	for i, s := range m.steps {
		found := withoutText(s.Resolve(platform.String()), rule, fitsWith(ports))
		problems = append(problems, located(found, m.name, i)...)
	}
	return problems
}

func isInsideFolder(
	ports []string,
) func(
	path string,
) bool {
	names := append([]string{domain.VarRef, domain.VarPlatform, domain.VarArrowNamespace}, ports...)
	return func(
		path string,
	) bool {
		return ownfolder.IsInside(path, names)
	}
}

func fitsWith(
	ports []string,
) func(
	text string,
	written string,
) bool {
	names := append(domain.ReservedVariableNames(), ports...)
	return func(
		text string,
		written string,
	) bool {
		return wildcard.Wildcard(text, written, names)
	}
}

func located(
	problems []Problem,
	method string,
	index int,
) []Problem {
	found := slices.Clone(problems)
	for i := range found {
		found[i].Method = method
		found[i].Step = &index
	}
	return found
}

func hasPlainPorts(
	extension domain.Arrow,
) bool {
	return len(plainPorts(extension)) == len(extension.Netbridge)
}

func plainPorts(
	extension domain.Arrow,
) (names []string) {
	for _, port := range extension.Netbridge {
		if !plainname.PlainName(port.Name) {
			continue
		}
		names = append(names, port.Name)
	}
	return names
}
