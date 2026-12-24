package assembler

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal/plainvalue"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/domain/stepreferences"
)

type extensionRun struct {
	family  *family
	folders func(ctx context.Context, target domain.Target) []string
	os      domain.OS
}

func (e *extensionRun) is(
	ctx context.Context,
	requested run,
) (bool, error) {
	if requested.arrow.Extends != nil || !requested.isPlanned {
		return requested.arrow.Extends != nil, nil
	}
	return e.family.wasExtension(ctx, requested.ns)
}

func (e *extensionRun) requireAccepted(
	ctx context.Context,
	requested run,
) error {
	if requested.leaves() {
		return nil
	}
	return e.family.requireFit(ctx, requested.ns, requested.arrow)
}

func (e *extensionRun) filledIn(
	ctx context.Context,
	requested run,
	vars map[string]string,
) (ResolvedExecution, error) {
	folder, err := e.family.parentFolder(ctx, requested.ns)
	if err != nil {
		return ResolvedExecution{}, err
	}
	filled := ResolvedExecution{Steps: requested.steps, Variables: maps.Clone(vars)}
	maps.Copy(filled.Variables, folder)
	folders := e.folders(ctx, requested.target)
	if requested.leaves() {
		filled.Steps, filled.LeftOut = e.withoutRunsReadByShell(requested.steps, filled.Variables, folders)
		return filled, nil
	}
	problems := e.problemsOf(requested, filled.Variables, folders)
	if len(problems) > 0 {
		return ResolvedExecution{}, apperrors.NewExtensionNotAccepted(requested.ns, problems)
	}
	return filled, nil
}

func (e *extensionRun) withoutRunsReadByShell(
	steps []domainStep.Step,
	vars map[string]string,
	folders []string,
) (kept []domainStep.Step, leftOut []LeftOutStep) {
	kept = slices.Clone(steps)
	for i, step := range steps {
		names := e.readByShell(step, vars, folders)
		if len(names) == 0 {
			continue
		}
		kept[i] = domainStep.NewRunStep(step.Title(), "", false, "", step.ExitOnFailure())
		leftOut = append(leftOut, LeftOutStep{Title: step.Title(), Names: names})
	}
	return kept, leftOut
}

func (e *extensionRun) problemsOf(
	requested run,
	vars map[string]string,
	folders []string,
) (problems []extensionfit.Problem) {
	method := strings.TrimPrefix(requested.method, "_")
	for i, step := range requested.written() {
		names := e.readByShell(step, vars, folders)
		problems = append(problems, notPlain(method, i, names, vars)...)
	}
	return problems
}

func notPlain(
	method string,
	step int,
	names []string,
	vars map[string]string,
) (problems []extensionfit.Problem) {
	for _, name := range names {
		problems = append(problems, extensionfit.Problem{
			Rule: extensionfit.RuleValueNotPlain, Method: method, Step: &step, Text: textOf(name, vars),
		})
	}
	return problems
}

func textOf(
	name string,
	vars map[string]string,
) string {
	value, isFilledIn := vars[name]
	if !isFilledIn {
		return "${" + name + "}"
	}
	return value
}

func (e *extensionRun) readByShell(
	step domainStep.Step,
	vars map[string]string,
	folders []string,
) []string {
	if step.Type() != domainStep.StepTypeRun {
		return nil
	}
	named := stepreferences.StepReferences([]domainStep.Step{step.Resolve(e.os.String())})
	return slices.DeleteFunc(slices.Sorted(maps.Keys(named)), func(name string) bool { return isPlain(name, vars, folders) })
}

func isPlain(
	name string,
	vars map[string]string,
	folders []string,
) bool {
	value, isFilledIn := vars[name]
	if !isFilledIn {
		return false
	}
	return !isWrittenByOthers(name) || plainvalue.PlainValue(authoredPart(value, folders))
}

func isWrittenByOthers(
	name string,
) bool {
	isOwnVersion := name == domain.VarRef || name == domain.VarArrowNamespace
	return isOwnVersion || strings.Contains(name, domain.NamespaceSeparator)
}

func authoredPart(
	value string,
	folders []string,
) string {
	for _, folder := range folders {
		rest, isInside := strings.CutPrefix(value, folder)
		if isInside && (rest == "" || filepath.ToSlash(rest)[0] == '/') {
			return filepath.ToSlash(rest)
		}
	}
	return value
}
