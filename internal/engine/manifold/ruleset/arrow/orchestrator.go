package arrow

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionrule"
)

func AllPrecompile() []PrecompileRule {
	return []PrecompileRule{
		MetadataRule{},
		VariablesRule{},
		NetbridgeRule{},
		BaseIntegrityRule{},
		OverrideableKeysRule{},
		OverrideableCoverageRule{},
		extensionrule.ShapeRule{},
		extensionrule.WildcardRule{},
	}
}

// AllCompiled returns all rules that run after OS-specific compilation.
func AllCompiled() []CompiledRule {
	return []CompiledRule{
		ToolsServicesRule{},
		ExportStaticRule{},
		VariableRefsRule{},
		ServicePackageRule{},
		LifecyclePairsRule{},
		ServiceConsumerLifecycleRule{},
		TimeoutFormatRule{},
		MethodStatesRule{},
		NoDependenciesStepRule{},
		RunUIRule{},
		ExposeEntriesRule{},
		PortableNameRule{},
	}
}

// RunPrecompile executes all precompile rules concurrently and collects all errors.
func RunPrecompile(
	ctx context.Context,
	manifest *domain.Arrow,
	precompiled map[string]models.PrecompiledTarget,
) error {
	var (
		mu      sync.Mutex
		allErrs aerrors.RuleErrors
	)

	var wg sync.WaitGroup
	for _, r := range AllPrecompile() {
		wg.Add(1)
		go func(r PrecompileRule) {
			defer wg.Done()
			errs := r.Validate(manifest, precompiled)
			if len(errs) == 0 {
				return
			}
			mu.Lock()
			allErrs = append(allErrs, errs...)
			mu.Unlock()
		}(r)
	}
	wg.Wait()

	if len(allErrs) == 0 {
		return nil
	}
	return allErrs
}

// RunCompiled executes all compiled rules concurrently and collects all errors.
func RunCompiled(
	ctx context.Context,
	manifest *domain.Arrow,
) error {
	var (
		mu      sync.Mutex
		allErrs aerrors.RuleErrors
	)

	var wg sync.WaitGroup
	for _, r := range AllCompiled() {
		wg.Add(1)
		go func(r CompiledRule) {
			defer wg.Done()
			errs := r.Validate(manifest)
			if len(errs) == 0 {
				return
			}
			mu.Lock()
			allErrs = append(allErrs, errs...)
			mu.Unlock()
		}(r)
	}
	wg.Wait()

	if len(allErrs) == 0 {
		return nil
	}
	return allErrs
}
