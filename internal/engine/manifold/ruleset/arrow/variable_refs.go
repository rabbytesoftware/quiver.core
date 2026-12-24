package arrow

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
)

var varTokenRe = regexp.MustCompile(`\$\{([^}]+)\}`)

type VariableRefsRule struct{}

func (VariableRefsRule) Name() string { return "variable_refs" }

func (VariableRefsRule) Validate(
	m *domain.Arrow,
) aerrors.RuleErrors {
	known := buildKnownVars(m)
	preinstalledKnown := buildPreinstalledKnownVars(m)
	var errs aerrors.RuleErrors
	for os, t := range m.Targets {
		errs = append(errs, checkCompiledTargetVariableRefs(string(os), t, known, preinstalledKnown)...)
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}

func buildKnownVars(
	m *domain.Arrow,
) map[string]bool {
	known := map[string]bool{
		"WORKDIR":               true,
		"INSTALL_PATH":          true,
		"ARROW_NAMESPACE":       true,
		"PLATFORM":              true,
		"REF":                   true,
		domain.VarArrowUIListen: true,
		domain.VarArrowApp:      true,
	}
	for _, v := range m.Variables {
		known[v.Name] = true
	}
	for _, p := range m.Netbridge {
		known[p.Name] = true
	}
	known[domain.VarParentPath] = m.Extends != nil
	return known
}

func buildPreinstalledKnownVars(
	m *domain.Arrow,
) map[string]bool {
	known := map[string]bool{
		"ARROW_NAMESPACE": true,
		"PLATFORM":        true,
		"REF":             true,
	}
	for _, v := range m.Variables {
		if v.Default == "" {
			continue
		}
		known[v.Name] = true
	}
	known[domain.VarParentPath] = false
	return known
}

func outsideCommands(
	known map[string]bool,
) map[string]bool {
	names := maps.Clone(known)
	delete(names, domain.VarParentPath)
	return names
}

func checkCompiledTargetVariableRefs(
	key string,
	t domain.Target,
	known map[string]bool,
	preinstalledKnown map[string]bool,
) aerrors.RuleErrors {
	prefix := fmt.Sprintf("targets[%s]", key)
	var errs aerrors.RuleErrors

	allSteps := []step.StepList{
		t.Lifecycle.Install,
		t.Lifecycle.Update,
		t.Lifecycle.Execute,
		t.Lifecycle.Stop,
		t.Lifecycle.Uninstall,
	}
	for _, steps := range allSteps {
		errs = append(errs, checkStepListVars(prefix, steps, known)...)
	}
	errs = append(errs, checkStepListVars(prefix, t.Lifecycle.Preinstalled, preinstalledKnown)...)
	for methodName, method := range t.Methods {
		methodPrefix := fmt.Sprintf("targets[%s].methods[%s]", key, methodName)
		errs = append(errs, checkStepListVars(methodPrefix, method.Steps, known)...)
	}
	return errs
}

func checkStepListVars(
	prefix string,
	steps step.StepList,
	known map[string]bool,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	for _, s := range steps {
		errs = append(errs, checkCompiledStepVars(prefix, s, known)...)
	}
	return errs
}

func overrideableValues(
	ov step.Overrideable[string],
) []string {
	vals := make([]string, 0, 1+len(ov.OSArch))
	vals = append(vals, ov.Default)
	for _, v := range ov.OSArch {
		vals = append(vals, v)
	}
	return vals
}

func checkCompiledStepVars(
	prefix string,
	s step.Step,
	known map[string]bool,
) aerrors.RuleErrors {
	switch rs := s.(type) {
	case step.RunStep:
		return checkRunStepVars(prefix, rs, known)
	case step.FetchStep:
		return checkFetchStepVars(prefix, rs, outsideCommands(known))
	case step.ExtractStep:
		return checkFromToVars(prefix, rs.From, rs.To, outsideCommands(known))
	case step.PortableStep:
		return checkFromToVars(prefix, rs.From, rs.To, outsideCommands(known))
	default:
		return nil
	}
}

func checkRunStepVars(
	prefix string,
	run step.RunStep,
	known map[string]bool,
) aerrors.RuleErrors {
	errs := checkVarTokens(prefix, "command", overrideableValues(run.Command), known)
	if run.UI == nil {
		return errs
	}
	return append(errs, checkNoParentPath(prefix, "ui.static", []string{run.UI.Static})...)
}

func checkFetchStepVars(
	prefix string,
	fetch step.FetchStep,
	known map[string]bool,
) aerrors.RuleErrors {
	return slices.Concat(
		checkVarTokens(prefix, "url", overrideableValues(fetch.URL), known),
		checkVarTokens(prefix, "to", overrideableValues(fetch.To), known),
		checkNoParentPath(prefix, "checksum", overrideableValues(fetch.Checksum)),
	)
}

func checkFromToVars(
	prefix string,
	from step.Overrideable[string],
	to step.Overrideable[string],
	known map[string]bool,
) aerrors.RuleErrors {
	return slices.Concat(
		checkVarTokens(prefix, "from", overrideableValues(from), known),
		checkVarTokens(prefix, "to", overrideableValues(to), known),
	)
}

func checkNoParentPath(
	prefix string,
	field string,
	values []string,
) (errs aerrors.RuleErrors) {
	for _, value := range values {
		if !slices.Contains(extractVarTokens(value), domain.VarParentPath) {
			continue
		}
		errs = append(errs, unresolvedVariable(prefix, field, domain.VarParentPath))
	}
	return errs
}

func checkVarTokens(
	prefix string,
	field string,
	values []string,
	known map[string]bool,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	for _, v := range values {
		errs = append(errs, checkSingleValueTokens(prefix, field, v, known)...)
	}
	return errs
}

func checkSingleValueTokens(
	prefix string,
	field string,
	v string,
	known map[string]bool,
) aerrors.RuleErrors {
	var errs aerrors.RuleErrors
	for _, token := range extractVarTokens(v) {
		isOfAnotherArrow := strings.Contains(token, ".") || strings.Contains(token, ":")
		if isOfAnotherArrow || known[token] {
			continue
		}
		errs = append(errs, unresolvedVariable(prefix, field, token))
	}
	return errs
}

func unresolvedVariable(
	prefix string,
	field string,
	token string,
) aerrors.RuleError {
	return aerrors.RuleError{
		Field:   fmt.Sprintf("%s.%s", prefix, field),
		Rule:    "unresolved_variable",
		Message: fmt.Sprintf("unknown variable ${%s}", token),
	}
}

func extractVarTokens(
	s string,
) []string {
	matches := varTokenRe.FindAllStringSubmatch(s, -1)
	tokens := make([]string, 0, len(matches))
	for _, m := range matches {
		tokens = append(tokens, m[1])
	}
	return tokens
}
