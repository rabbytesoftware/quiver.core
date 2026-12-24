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
	folders func(ctx context.Context, target domain.Target) map[string]domain.Namespace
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
	parent, folder, err := e.family.parentFolder(ctx, requested.ns)
	if err != nil {
		return ResolvedExecution{}, err
	}
	filled := ResolvedExecution{Steps: requested.steps, Variables: maps.Clone(vars)}
	folders := e.folders(ctx, requested.target)
	folders[vars[domain.VarInstallPath]] = requested.ns
	if folder != "" {
		filled.Variables[domain.VarParentPath] = folder
		folders[folder] = parent
	}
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
	folders map[string]domain.Namespace,
) (kept []domainStep.Step, leftOut []LeftOutStep) {
	kept = slices.Clone(steps)
	for i, step := range steps {
		names := e.readByShell(step, vars, folders)
		run, isRun := step.(domainStep.RunStep)
		if !isRun || len(names) == 0 {
			continue
		}
		kept[i] = run.WithoutRunning()
		leftOut = append(leftOut, LeftOutStep{Title: step.Title(), Names: names})
	}
	return kept, leftOut
}

func (e *extensionRun) problemsOf(
	requested run,
	vars map[string]string,
	folders map[string]domain.Namespace,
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
	folders map[string]domain.Namespace,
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
	folders map[string]domain.Namespace,
) bool {
	value, isFilledIn := vars[name]
	if !isFilledIn {
		return false
	}
	folder, isInside := folderAround(value, folders)
	if !isInside {
		return !isWrittenByOthers(name) || plainvalue.PlainValue(value)
	}
	below := filepath.ToSlash(value[len(folder):])
	return plainvalue.PlainFolder(nameIn(folder, folders[folder])) && plainvalue.PlainValue(below)
}

func isWrittenByOthers(
	name string,
) bool {
	isOwnVersion := name == domain.VarRef || name == domain.VarArrowNamespace
	return isOwnVersion || strings.Contains(name, domain.NamespaceSeparator)
}

func folderAround(
	value string,
	folders map[string]domain.Namespace,
) (longest string, found bool) {
	for folder := range folders {
		rest, isInside := strings.CutPrefix(value, folder)
		isInside = isInside && folder != "" && (rest == "" || filepath.ToSlash(rest)[0] == '/')
		if !isInside || len(folder) < len(longest) {
			continue
		}
		longest, found = folder, true
	}
	return longest, found
}

func nameIn(
	folder string,
	ns domain.Namespace,
) string {
	path := filepath.ToSlash(folder)
	_, name, isBelowHost := strings.Cut(path, "/"+ns.Domain()+"/")
	if !isBelowHost {
		return path
	}
	return ns.Domain() + "/" + name
}
