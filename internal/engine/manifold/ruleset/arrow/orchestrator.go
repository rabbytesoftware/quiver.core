package arrow

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionlimits"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionshape"
)

// AllPrecompile returns all rules that run before OS compilation.
func AllPrecompile() []PrecompileRule {
	return []PrecompileRule{
		MetadataRule{},
		VariablesRule{},
		NetbridgeRule{},
		BaseIntegrityRule{},
		OverrideableKeysRule{},
		OverrideableCoverageRule{},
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

func RunPrecompile(
	ctx context.Context,
	manifest *domain.Arrow,
	precompiled map[string]models.PrecompiledTarget,
) error {
	var mu sync.Mutex
	allErrs := extensionshape.ExtensionShape(manifest)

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

func RunCompiled(
	ctx context.Context,
	manifest *domain.Arrow,
) error {
	var mu sync.Mutex
	allErrs := extensionlimits.ExtensionLimits(manifest)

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
