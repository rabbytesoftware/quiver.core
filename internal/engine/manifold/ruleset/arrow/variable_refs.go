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
	known[domain.VarParentPath] = m.Extends != nil
	preinstalledKnown := withoutParentPath(buildPreinstalledKnownVars(m))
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
	return known
}

// buildPreinstalledKnownVars is the strict subset buildKnownVars offers every
// other lifecycle. A preinstalled probe runs before any aggregate, workdir,
// execution or netbridge port allocation exists for the namespace — see
// arrow/preinstalled.go's preinstalledVars, which is the actual variable set
// a probe is expanded against and this mirrors exactly. WORKDIR/INSTALL_PATH
// and netbridge port names are never legal here, even though they are legal
// everywhere else: nothing supplies them at probe time, so a step referencing
// one would not fail to validate, it would silently expand to empty and
// change what the step's command actually does. A manifest variable with no
// default is excluded for the identical reason — preinstalledVars only adds a
// variable when it has one.
func buildPreinstalledKnownVars(
	m *domain.Arrow,
) map[string]bool {
	known := map[string]bool{
		"ARROW_NAMESPACE": true,
		"PLATFORM":        true,
		"REF":             true,
	}
	for _, v := range m.Variables {
		if v.Default != "" {
			known[v.Name] = true
		}
	}
	return known
}

func withoutParentPath(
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
	var errs aerrors.RuleErrors
	elsewhere := withoutParentPath(known)
	switch rs := s.(type) {
	case step.RunStep:
		errs = append(errs, checkVarTokens(prefix, "command", overrideableValues(rs.Command), known)...)
	case step.FetchStep:
		errs = append(errs, checkVarTokens(prefix, "url", overrideableValues(rs.URL), elsewhere)...)
		errs = append(errs, checkVarTokens(prefix, "to", overrideableValues(rs.To), elsewhere)...)
		errs = append(errs, checkNoParentPath(prefix, "checksum", overrideableValues(rs.Checksum))...)
	case step.ExtractStep:
		errs = append(errs, checkVarTokens(prefix, "from", overrideableValues(rs.From), elsewhere)...)
		errs = append(errs, checkVarTokens(prefix, "to", overrideableValues(rs.To), elsewhere)...)
	case step.PortableStep:
		errs = append(errs, checkVarTokens(prefix, "from", overrideableValues(rs.From), elsewhere)...)
		errs = append(errs, checkVarTokens(prefix, "to", overrideableValues(rs.To), elsewhere)...)
	}
	return errs
}

func checkNoParentPath(
	prefix string,
	field string,
	values []string,
) aerrors.RuleErrors {
	for _, value := range values {
		if !slices.Contains(extractVarTokens(value), domain.VarParentPath) {
			continue
		}
		return checkSingleValueTokens(prefix, field, "${"+domain.VarParentPath+"}", nil)
	}
	return nil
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
		if strings.Contains(token, ".") || strings.Contains(token, ":") {
			continue
		}
		if !known[token] {
			errs = append(errs, aerrors.RuleError{
				Field:   fmt.Sprintf("%s.%s", prefix, field),
				Rule:    "unresolved_variable",
				Message: fmt.Sprintf("unknown variable ${%s}", token),
			})
		}
	}
	return errs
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
