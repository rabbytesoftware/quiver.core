package basechain

import (
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
)

func BaseChain(
	key string,
	targets map[string]models.PrecompiledTarget,
) (models.PrecompiledTarget, error) {
	return walkBaseChain(key, targets, make(map[string]bool))
}

func walkBaseChain(
	key string,
	targets map[string]models.PrecompiledTarget,
	visited map[string]bool,
) (models.PrecompiledTarget, error) {
	if visited[key] {
		return models.PrecompiledTarget{}, fmt.Errorf("base: cycle detected involving %q", key)
	}
	t, ok := targets[key]
	if !ok {
		return models.PrecompiledTarget{}, fmt.Errorf("base: target %q not found", key)
	}
	if t.Base == "" {
		return t, nil
	}

	visited[key] = true
	parent, err := walkBaseChain(t.Base, targets, visited)
	if err != nil {
		return models.PrecompiledTarget{}, err
	}
	return mergeTargets(parent, t), nil
}

func mergeTargets(
	parent models.PrecompiledTarget,
	child models.PrecompiledTarget,
) models.PrecompiledTarget {
	return models.PrecompiledTarget{
		Base:         "",
		Requirements: mergeRequirements(parent.Requirements, child.Requirements),
		Tools:        mergeNamespaces(parent.Tools, child.Tools),
		Services:     mergeNamespaces(parent.Services, child.Services),
		Exports:      mergeExports(parent.Exports, child.Exports),
		Lifecycle:    mergeLifecycle(parent.Lifecycle, child.Lifecycle),
		Methods:      mergeMethods(parent.Methods, child.Methods),
		MethodOrder:  mergeMethodOrder(parent.MethodOrder, child.MethodOrder),
		Expose:       mergeExpose(parent.Expose, child.Expose),
	}
}

func mergeExpose(
	parent domain.Expose,
	child domain.Expose,
) domain.Expose {
	return domain.Expose{
		CLI:     mergeExposeEntries(parent.CLI, child.CLI),
		Desktop: mergeExposeEntries(parent.Desktop, child.Desktop),
	}
}

func mergeExposeEntries(
	parent []domain.ExposeEntry,
	child []domain.ExposeEntry,
) []domain.ExposeEntry {
	if child != nil {
		return child
	}
	return parent
}

func mergeRequirements(
	parent domain.Requirement,
	child domain.Requirement,
) domain.Requirement {
	r := parent
	if child.CpuCores != 0 {
		r.CpuCores = child.CpuCores
	}
	if child.MemoryGB != 0 {
		r.MemoryGB = child.MemoryGB
	}
	if child.DiskGB != 0 {
		r.DiskGB = child.DiskGB
	}
	return r
}

func mergeNamespaces(
	parent []domain.Namespace,
	child []domain.Namespace,
) []domain.Namespace {
	if child != nil {
		return child
	}
	return parent
}

func mergeExports(
	parent map[string]step.Overrideable[string],
	child map[string]step.Overrideable[string],
) map[string]step.Overrideable[string] {
	if len(parent) == 0 && len(child) == 0 {
		return nil
	}
	result := make(map[string]step.Overrideable[string], len(parent)+len(child))
	for k, v := range parent {
		result[k] = v
	}
	for k, v := range child {
		result[k] = v
	}
	return result
}

func mergeLifecycle(
	parent domain.TargetLifecycle,
	child domain.TargetLifecycle,
) domain.TargetLifecycle {
	return domain.TargetLifecycle{
		Install:      mergeStepList(parent.Install, child.Install),
		Update:       mergeStepList(parent.Update, child.Update),
		Execute:      mergeStepList(parent.Execute, child.Execute),
		Stop:         mergeStepList(parent.Stop, child.Stop),
		Uninstall:    mergeStepList(parent.Uninstall, child.Uninstall),
		Preinstalled: mergeStepList(parent.Preinstalled, child.Preinstalled),
	}
}

func mergeMethods(
	parent map[string]domain.Method,
	child map[string]domain.Method,
) map[string]domain.Method {
	if len(parent) == 0 && len(child) == 0 {
		return nil
	}
	result := make(map[string]domain.Method, len(parent)+len(child))
	for k, v := range parent {
		result[k] = v
	}
	for k, v := range child {
		result[k] = v
	}
	return result
}

func mergeMethodOrder(
	parent []string,
	child []string,
) []string {
	added := slices.DeleteFunc(slices.Clone(child), func(name string) bool {
		return slices.Contains(parent, name)
	})
	return slices.Concat(parent, added)
}

func mergeStepList(
	parent step.StepList,
	child step.StepList,
) step.StepList {
	if child != nil {
		return child
	}
	return parent
}
