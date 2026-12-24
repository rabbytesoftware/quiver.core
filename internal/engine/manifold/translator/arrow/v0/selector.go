package v0

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0/internal/basechain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0/internal/osmatch"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0/internal/steplist"
)

type selector struct{}

func (s *selector) SelectTarget(
	precompiled map[string]models.PrecompiledTarget,
	os domain.OS,
) (domain.Target, error) {
	return SelectTarget(precompiled, os)
}

func SelectTarget(
	precompiled map[string]models.PrecompiledTarget,
	os domain.OS,
) (domain.Target, error) {
	winnerKey, err := findWinner(precompiled, os)
	if err != nil {
		return domain.Target{}, err
	}

	t, err := basechain.BaseChain(winnerKey, precompiled)
	if err != nil {
		return domain.Target{}, err
	}

	return buildResolvedTarget(t, os)
}

// IsAbstractTarget reports whether key is an abstract target (starts with "_").
func IsAbstractTarget(key string) bool {
	return strings.HasPrefix(key, "_")
}

func findWinner(targets map[string]models.PrecompiledTarget, os domain.OS) (string, error) {
	bestKey := ""
	tieKey := ""
	bestRank := -1

	for key := range targets {
		bestKey, tieKey, bestRank = updateBest(bestKey, tieKey, bestRank, key, os)
	}

	if tieKey != "" {
		return "", &models.AmbiguousTargetError{Key1: bestKey, Key2: tieKey, OS: string(os)}
	}
	if bestKey == "" {
		return "", models.ErrNoTargetForOS
	}
	return bestKey, nil
}

func updateBest(
	bestKey string,
	tieKey string,
	bestRank int,
	key string,
	os domain.OS,
) (string, string, int) {
	if IsAbstractTarget(key) {
		return bestKey, tieKey, bestRank
	}
	if !osmatch.Matches(key, os) {
		return bestKey, tieKey, bestRank
	}

	rank := osmatch.Specificity(key)
	if rank > bestRank {
		return key, "", rank
	}
	if rank == bestRank {
		return bestKey, key, bestRank
	}
	return bestKey, tieKey, bestRank
}

func buildResolvedTarget(
	t models.PrecompiledTarget,
	os domain.OS,
) (domain.Target, error) {
	exports, err := resolveExports(t.Exports, os)
	if err != nil {
		return domain.Target{}, err
	}

	lifecycle, err := resolveLifecycle(t.Lifecycle, os)
	if err != nil {
		return domain.Target{}, err
	}

	methods, err := resolveMethods(t.Methods, os)
	if err != nil {
		return domain.Target{}, err
	}

	return domain.Target{
		Requirements: t.Requirements,
		Tools:        toDepEdges(t.Tools, domain.ToolDep),
		Services:     toDepEdges(t.Services, domain.ServiceDep),
		Exports:      exports,
		Lifecycle:    lifecycle,
		Methods:      methods,
		MethodOrder:  t.MethodOrder,
		Expose:       t.Expose,
	}, nil
}

func resolveExports(
	exports map[string]step.Overrideable[string],
	os domain.OS,
) (map[string]string, error) {
	result := make(map[string]string, len(exports))
	var failed error
	for name, export := range exports {
		val, err := resolveExport(name, export, os)
		result[name] = val
		failed = cmp.Or(failed, err)
	}
	if failed != nil {
		return nil, failed
	}
	return result, nil
}

func resolveExport(
	name string,
	export step.Overrideable[string],
	os domain.OS,
) (string, error) {
	val, err := osmatch.Value(export, os)
	if err != nil {
		return "", fmt.Errorf("export %q: %w", name, err)
	}
	return val, nil
}

func resolveLifecycle(
	lc domain.TargetLifecycle,
	os domain.OS,
) (domain.TargetLifecycle, error) {
	var out domain.TargetLifecycle
	var failed error

	for _, l := range []struct {
		name string
		src  step.StepList
		dst  *step.StepList
	}{
		{"install", lc.Install, &out.Install},
		{"update", lc.Update, &out.Update},
		{"execute", lc.Execute, &out.Execute},
		{"stop", lc.Stop, &out.Stop},
		{"uninstall", lc.Uninstall, &out.Uninstall},
		{"preinstalled", lc.Preinstalled, &out.Preinstalled},
	} {
		steps, err := resolveSteps(l.name, l.src, os)
		*l.dst = steps
		failed = cmp.Or(failed, err)
	}

	if failed != nil {
		return domain.TargetLifecycle{}, failed
	}
	return out, nil
}

func resolveSteps(
	hook string,
	steps step.StepList,
	os domain.OS,
) (step.StepList, error) {
	resolved, err := steplist.StepList(steps, os)
	if err != nil {
		return nil, fmt.Errorf("lifecycle %s: %w", hook, err)
	}
	return resolved, nil
}

func resolveMethods(
	methods map[string]domain.Method,
	os domain.OS,
) (map[string]domain.Method, error) {
	result := make(map[string]domain.Method, len(methods))
	var failed error
	for name, m := range methods {
		method, err := resolveMethod(name, m, os)
		result[name] = method
		failed = cmp.Or(failed, err)
	}
	if failed != nil {
		return nil, failed
	}
	return result, nil
}

func resolveMethod(
	name string,
	m domain.Method,
	os domain.OS,
) (domain.Method, error) {
	steps, err := steplist.StepList(m.Steps, os)
	if err != nil {
		return domain.Method{}, fmt.Errorf("method %q: %w", name, err)
	}
	return domain.Method{AvailableIn: m.AvailableIn, Steps: steps}, nil
}

func toDepEdges(namespaces []domain.Namespace, depType domain.DepType) []domain.DependencyEdge {
	edges := make([]domain.DependencyEdge, len(namespaces))
	for i, ns := range namespaces {
		edges[i] = domain.DependencyEdge{
			Namespace:  ns,
			Constraint: ns.Ref(),
			Type:       depType,
		}
	}
	return edges
}
