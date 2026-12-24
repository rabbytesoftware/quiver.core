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
) (map[string]string, error) {
	folder, err := e.family.parentFolder(ctx, requested.ns)
	if err != nil {
		return nil, err
	}
	filled := maps.Clone(vars)
	maps.Copy(filled, folder)
	readByShell := e.valuesReadByShell(ctx, requested.target, vars)
	if requested.leaves() {
		return without(filled, readByShell), nil
	}
	problems := e.problemsOf(requested, readByShell)
	if len(problems) > 0 {
		return nil, apperrors.NewExtensionNotAccepted(requested.ns, problems)
	}
	return filled, nil
}

func without(
	vars map[string]string,
	left map[string]string,
) map[string]string {
	kept := maps.Clone(vars)
	maps.DeleteFunc(kept, func(name, _ string) bool { return left[name] != "" })
	return kept
}

func (e *extensionRun) valuesReadByShell(
	ctx context.Context,
	target domain.Target,
	vars map[string]string,
) map[string]string {
	folders := e.folders(ctx, target)
	values := maps.Clone(vars)
	maps.DeleteFunc(values, func(name, value string) bool {
		return !isWrittenByOthers(name) || plainvalue.PlainValue(authoredPart(value, folders))
	})
	return values
}

func isWrittenByOthers(
	name string,
) bool {
	return isOwnVersion(name) || strings.Contains(name, domain.NamespaceSeparator)
}

func isOwnVersion(
	name string,
) bool {
	return name == domain.VarRef || name == domain.VarArrowNamespace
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

func (e *extensionRun) problemsOf(
	requested run,
	readByShell map[string]string,
) (problems []extensionfit.Problem) {
	method := strings.TrimPrefix(requested.method, "_")
	for _, name := range slices.Sorted(maps.Keys(readByShell)) {
		problems = append(problems, e.problemsWith(requested.written(), method, name, readByShell[name])...)
	}
	return problems
}

func (e *extensionRun) problemsWith(
	steps []domainStep.Step,
	method string,
	name string,
	value string,
) []extensionfit.Problem {
	found := e.problemsIn(steps, method, name, value)
	if len(found) > 0 || !isOwnVersion(name) {
		return found
	}
	return []extensionfit.Problem{{Rule: extensionfit.RuleValueNotPlain, Text: value}}
}

func (e *extensionRun) problemsIn(
	steps []domainStep.Step,
	method string,
	name string,
	value string,
) (problems []extensionfit.Problem) {
	for i, step := range steps {
		if !e.isRunNaming(step, name) {
			continue
		}
		problems = append(problems, extensionfit.Problem{
			Rule: extensionfit.RuleValueNotPlain, Method: method, Step: &i, Text: value,
		})
	}
	return problems
}

func (e *extensionRun) isRunNaming(
	step domainStep.Step,
	name string,
) bool {
	if step.Type() != domainStep.StepTypeRun {
		return false
	}
	_, names := stepreferences.StepReferences([]domainStep.Step{step.Resolve(e.os.String())})[name]
	return names
}
