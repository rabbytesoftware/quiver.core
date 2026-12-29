package extensionfit

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/internal/extensionfit/internal/wildcard"
)

var (
	plainIdentity = regexp.MustCompile(`^[A-Za-z0-9._+/@:=*-]+$`)
	plainRef      = regexp.MustCompile(`^[A-Za-z0-9._+/@:=][A-Za-z0-9._+/@:=-]*$`)
)

func ExtensionFit(
	versions []domain.Arrow,
	parent domain.Namespace,
	extension domain.Arrow,
	platform domain.OS,
) aerrors.RuleErrors {
	var fewest aerrors.RuleErrors
	isFirst := true
	for _, version := range versions {
		if version.Namespace.BareNamespace() != parent {
			continue
		}
		problems := problemsWith(version, parent, extension, platform)
		if isFirst || len(problems) < len(fewest) {
			fewest = problems
		}
		isFirst = false
	}
	return append(checkRelease(extension), fewest...)
}

func checkRelease(
	extension domain.Arrow,
) aerrors.RuleErrors {
	isPlain := plainIdentity.MatchString(extension.Namespace.String()) && plainRef.MatchString(extension.Resolved.Ref)
	if extension.Extends == nil || isPlain {
		return nil
	}
	return problem("extends", "release_not_plain",
		"release %q of %q holds a character no extension's version may have", extension.Resolved.Ref, extension.Namespace)
}

func problemsWith(
	version domain.Arrow,
	parent domain.Namespace,
	extension domain.Arrow,
	platform domain.OS,
) aerrors.RuleErrors {
	if extension.Extends == nil || extension.Extends.Arrow != parent {
		return problem("extends.arrow", "other_parent", "it must stay an extension of %s", parent)
	}
	position := slices.IndexFunc(version.Extensions, func(accepted domain.ExtensionType) bool {
		return accepted.Key == extension.Extends.Type
	})
	if position < 0 {
		return problem("extends.type", "unknown_extension_type", "%s has no extensions of type %q", parent, extension.Extends.Type)
	}
	accepted := version.Extensions[position]
	return append(checkParts(extension, accepted, platform), checkMethods(extension, accepted, platform)...)
}

func checkParts(
	extension domain.Arrow,
	accepted domain.ExtensionType,
	platform domain.OS,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	if len(extension.Netbridge) > 0 && !slices.Contains(accepted.Allow, "ports") {
		errs = problem("netbridge", "ports_not_allowed", "extensions of type %q can't have ports", accepted.Key)
	}
	target := extension.Targets[platform]
	hasDependencies := len(target.Tools)+len(target.Services) > 0
	if hasDependencies && !slices.Contains(accepted.Allow, "dependencies") {
		errs = append(errs, problem(fmt.Sprintf("targets[%s]", platform), "dependencies_not_allowed",
			"extensions of type %q can't have tools or services", accepted.Key)...)
	}
	return errs
}

func checkMethods(
	extension domain.Arrow,
	accepted domain.ExtensionType,
	platform domain.OS,
) aerrors.RuleErrors {
	filledIn := domain.ReservedVariableNames()
	for _, port := range extension.Netbridge {
		filledIn = append(filledIn, port.Name)
	}
	fits := func(text, written string) bool {
		return wildcard.Fits(text, written, filledIn)
	}
	var errs aerrors.RuleErrors
	methods := extension.Targets[platform].StepsByField()
	for _, name := range slices.Sorted(maps.Keys(methods)) {
		field := fmt.Sprintf("targets[%s].%s", platform, name)
		errs = append(errs, checkMethod(field, name, methods[name], accepted, fits)...)
	}
	return errs
}

func checkMethod(
	field string,
	name string,
	steps step.StepList,
	accepted domain.ExtensionType,
	fits func(text, written string) bool,
) aerrors.RuleErrors {
	if len(steps) == 0 {
		return nil
	}
	method, isBuiltIn := strings.CutPrefix(name, "lifecycle.")
	if !isBuiltIn {
		method = "methods"
	}
	rule, listed := accepted.RuleFor(method)
	if !listed {
		return problem(field, "method_not_allowed", "extensions of type %q can't have this", accepted.Key)
	}
	var errs aerrors.RuleErrors
	for i, s := range steps {
		errs = append(errs, checkStep(fmt.Sprintf("%s[%d]", field, i), s, rule, fits)...)
	}
	return errs
}

func checkStep(
	field string,
	s step.Step,
	rule domain.StepRule,
	fits func(text, written string) bool,
) aerrors.RuleErrors {
	switch written := s.(type) {
	case step.RunStep:
		return checkText(field+".command", written.Command.Default, rule.Run, fits)
	case step.FetchStep:
		return checkText(field+".url", written.URL.Default, rule.Fetch, fits)
	default:
		return nil
	}
}

func checkText(
	field string,
	written string,
	texts []string,
	fits func(text, written string) bool,
) aerrors.RuleErrors {
	if slices.ContainsFunc(texts, func(text string) bool { return fits(text, written) }) {
		return nil
	}
	return problem(field, "step_not_allowed", "%q fits none of the texts the extended arrow accepts", written)
}

func problem(
	field string,
	rule string,
	format string,
	args ...any,
) aerrors.RuleErrors {
	return aerrors.RuleErrors{{Field: field, Rule: rule, Message: fmt.Sprintf(format, args...)}}
}
