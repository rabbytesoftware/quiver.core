package extensionfit

import (
	"maps"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type method struct {
	name  string
	rule  string
	steps step.StepList
}

func methodsOf(
	target domain.Target,
) []method {
	lifecycle := []method{
		{name: domain.RuleInstall, rule: domain.RuleInstall, steps: target.Lifecycle.Install},
		{name: domain.RuleUpdate, rule: domain.RuleUpdate, steps: target.Lifecycle.Update},
		{name: domain.RuleExecute, rule: domain.RuleExecute, steps: target.Lifecycle.Execute},
		{name: domain.RuleStop, rule: domain.RuleStop, steps: target.Lifecycle.Stop},
		{name: domain.RuleUninstall, rule: domain.RuleUninstall, steps: target.Lifecycle.Uninstall},
	}
	written := slices.DeleteFunc(lifecycle, func(
		m method,
	) bool {
		return len(m.steps) == 0
	})
	for _, name := range slices.Sorted(maps.Keys(target.Methods)) {
		written = append(written, method{name: name, rule: domain.RuleCustomMethods, steps: target.Methods[name].Steps})
	}
	return written
}
