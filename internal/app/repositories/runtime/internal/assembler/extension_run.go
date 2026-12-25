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
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
) (domainRuntime.ResolvedExecution, error) {
	folder, err := e.family.parentFolder(ctx, requested.ns)
	if err != nil {
		return domainRuntime.ResolvedExecution{}, err
	}
	filled := domainRuntime.ResolvedExecution{Steps: requested.steps, Variables: maps.Clone(vars)}
	if folder != "" {
		filled.Variables[domain.VarParentPath] = folder
	}
	folders := append(e.folders(ctx, requested.target), vars[domain.VarInstallPath], folder)
	if requested.leaves() {
		filled.Steps, filled.Unfilled = e.withNamesAsWritten(ctx, requested, filled.Variables, folders)
		return filled, nil
	}
	problems := e.problemsOf(ctx, requested, filled.Variables, folders)
	if len(problems) > 0 {
		return domainRuntime.ResolvedExecution{}, apperrors.NewExtensionNotAccepted(requested.ns, problems)
	}
	return filled, nil
}

func (e *extensionRun) recorded(
	ctx context.Context,
	requested run,
	vars map[string]string,
) domainRuntime.ResolvedExecution {
	folders := append(e.folders(ctx, requested.target), vars[domain.VarInstallPath], vars[domain.VarParentPath])
	steps, unfilled := e.withNamesAsWritten(ctx, requested, vars, folders)
	return domainRuntime.ResolvedExecution{Steps: steps, Variables: vars, Unfilled: unfilled}
}

func (e *extensionRun) withNamesAsWritten(
	ctx context.Context,
	requested run,
	vars map[string]string,
	folders []string,
) (kept []domainStep.Step, unfilled []domainRuntime.UnfilledStep) {
	kept = slices.Clone(requested.steps)
	for i, step := range requested.steps {
		names := e.readByShell(ctx, requested, step, vars, folders)
		run, isRun := step.(domainStep.RunStep)
		if !isRun || len(names) == 0 {
			continue
		}
		kept[i] = run.LeavingAsWritten(names)
		unfilled = append(unfilled, domainRuntime.UnfilledStep{Title: step.Title(), Names: names})
	}
	return kept, unfilled
}

func (e *extensionRun) problemsOf(
	ctx context.Context,
	requested run,
	vars map[string]string,
	folders []string,
) (problems []extensionfit.Problem) {
	method := strings.TrimPrefix(requested.method, "_")
	for i, step := range requested.written() {
		names := e.readByShell(ctx, requested, step, vars, folders)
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
	ctx context.Context,
	requested run,
	step domainStep.Step,
	vars map[string]string,
	folders []string,
) []string {
	if step.Type() != domainStep.StepTypeRun {
		return nil
	}
	named := stepreferences.InnermostReferences([]domainStep.Step{step.Resolve(e.os.String())})
	return slices.DeleteFunc(slices.Sorted(maps.Keys(named)), func(name string) bool {
		_, isFilledIn := vars[name]
		return !isFilledIn && !requested.knows(name) || isFilledIn && e.isPlain(ctx, name, vars[name], folders)
	})
}

func (e *extensionRun) isPlain(
	ctx context.Context,
	name string,
	value string,
	folders []string,
) bool {
	folder, isInside := folderAround(value, folders)
	if !isInside {
		return !isWrittenByOthers(name) || plainvalue.PlainValue(value)
	}
	below := filepath.ToSlash(value[len(folder):])
	return plainvalue.PlainFolder(e.family.nameOf(ctx, folder)) && plainvalue.PlainValue(below)
}

func isWrittenByOthers(
	name string,
) bool {
	isOwnVersion := name == domain.VarRef || name == domain.VarArrowNamespace
	return isOwnVersion || strings.Contains(name, domain.NamespaceSeparator)
}

func folderAround(
	value string,
	folders []string,
) (longest string, found bool) {
	for _, folder := range folders {
		rest, isInside := strings.CutPrefix(value, folder)
		isInside = isInside && folder != "" && (rest == "" || filepath.ToSlash(rest)[0] == '/')
		if !isInside || len(folder) < len(longest) {
			continue
		}
		longest, found = folder, true
	}
	return longest, found
}
