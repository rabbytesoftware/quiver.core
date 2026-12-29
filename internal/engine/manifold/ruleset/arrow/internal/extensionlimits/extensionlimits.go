package extensionlimits

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionlimits/internal/ownfolder"
)

var plainName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func ExtensionLimits(
	manifest *domain.Arrow,
) aerrors.RuleErrors {
	if manifest.Extends == nil {
		return nil
	}
	errs := checkManifest(manifest)
	filledIn := []string{domain.VarRef, domain.VarPlatform, domain.VarArrowNamespace}
	for _, port := range manifest.Netbridge {
		filledIn = append(filledIn, port.Name)
	}
	for _, os := range manifest.CompatibleOS() {
		errs = append(errs, checkTarget(os, manifest.Targets[os], filledIn)...)
	}
	return errs
}

func checkManifest(
	manifest *domain.Arrow,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	if len(manifest.Variables) > 0 {
		errs = append(errs, forbidden("variables", "variables_not_allowed"))
	}
	if len(manifest.Extensions) > 0 {
		errs = append(errs, forbidden("extensions", "extensions_not_allowed"))
	}
	for i, port := range manifest.Netbridge {
		if plainName.MatchString(port.Name) && !domain.IsReservedVariable(port.Name) {
			continue
		}
		errs = append(errs, forbidden(fmt.Sprintf("netbridge[%d].name", i), "ports_not_allowed"))
	}
	return errs
}

func checkTarget(
	os domain.OS,
	target domain.Target,
	filledIn []string,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	field := fmt.Sprintf("targets[%s]", os)
	if !target.Expose.IsEmpty() {
		errs = append(errs, forbidden(field+".expose", "expose_not_allowed"))
	}
	if len(target.Lifecycle.Preinstalled) > 0 {
		errs = append(errs, forbidden(field+".lifecycle.preinstalled", "method_not_allowed"))
	}
	methods := map[string]step.StepList{
		".lifecycle.install":   target.Lifecycle.Install,
		".lifecycle.update":    target.Lifecycle.Update,
		".lifecycle.execute":   target.Lifecycle.Execute,
		".lifecycle.stop":      target.Lifecycle.Stop,
		".lifecycle.uninstall": target.Lifecycle.Uninstall,
	}
	for name, method := range target.Methods {
		methods[".methods."+name] = method.Steps
	}
	for _, name := range slices.Sorted(maps.Keys(methods)) {
		errs = append(errs, checkSteps(field+name, methods[name], filledIn)...)
	}
	return errs
}

func checkSteps(
	method string,
	steps step.StepList,
	filledIn []string,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	for i, s := range steps {
		errs = append(errs, checkStep(fmt.Sprintf("%s[%d]", method, i), s, filledIn)...)
	}
	return errs
}

func checkStep(
	field string,
	s step.Step,
	filledIn []string,
) aerrors.RuleErrors {
	switch written := s.(type) {
	case step.RunStep:
		return checkRun(field, written)
	case step.FetchStep:
		return checkPath(field+".to", written.To.Default, filledIn)
	case step.ExtractStep:
		return checkFromTo(field, written.From.Default, written.To.Default, filledIn)
	case step.PortableStep:
		return checkFromTo(field, written.From.Default, written.To.Default, filledIn)
	default:
		return nil
	}
}

func checkRun(
	field string,
	run step.RunStep,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	if run.Elevated.Default {
		errs = append(errs, forbidden(field+".elevated", "elevated_not_allowed"))
	}
	if run.UI != nil {
		errs = append(errs, forbidden(field+".ui", "ui_not_allowed"))
	}
	return errs
}

func checkFromTo(
	field string,
	from string,
	to string,
	filledIn []string,
) aerrors.RuleErrors {
	return append(checkPath(field+".from", from, filledIn), checkPath(field+".to", to, filledIn)...)
}

func checkPath(
	field string,
	path string,
	filledIn []string,
) aerrors.RuleErrors {
	if ownfolder.IsInside(path, filledIn) {
		return nil
	}
	return aerrors.RuleErrors{{
		Field:   field,
		Rule:    "outside_folder",
		Message: fmt.Sprintf("path %q leaves the folder of the extension", path),
	}}
}

func forbidden(
	field string,
	rule string,
) aerrors.RuleError {
	return aerrors.RuleError{Field: field, Rule: rule, Message: "no extension may have this"}
}
