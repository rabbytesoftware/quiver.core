package extensionfit

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
)

const methodPreinstalled = "preinstalled"

func ExtensionFit(
	parent domain.Arrow,
	extension domain.Arrow,
	platform domain.OS,
) (problems []Problem) {
	target := extension.Targets[platform]
	problems = append(problems, neverInArrow(extension, target)...)
	extendsParent := extension.Extends != nil && extension.Extends.Arrow == parent.Namespace.BareNamespace()
	if !extendsParent {
		problems = append(problems, Problem{Rule: RuleOtherParent})
	}
	accepted, isKnown := typeOf(parent, extension)
	if !isKnown {
		problems = append(problems, Problem{Rule: RuleUnknownType})
		return append(problems, neverInMethods(extension, target, platform)...)
	}
	problems = append(problems, notAllowedByType(extension, target, accepted)...)
	problems = append(problems, neverInMethods(extension, target, platform)...)
	return append(problems, unlistedInMethods(extension, target, platform, accepted)...)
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
	if len(extension.Netbridge) > 0 && !accepted.Allows(allowance.Ports) {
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
	ports := portNames(extension)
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
		found := neverAllowed(s.Resolve(platform.String()), ports)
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
	ports := portNames(extension)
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
		found := withoutText(s.Resolve(platform.String()), rule, ports)
		problems = append(problems, located(found, m.name, i)...)
	}
	return problems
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

func portNames(
	extension domain.Arrow,
) []string {
	names := make([]string, len(extension.Netbridge))
	for i, port := range extension.Netbridge {
		names[i] = port.Name
	}
	return names
}
