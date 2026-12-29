package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestTarget_StepsByField(
	t *testing.T,
) {
	named := func(title string) step.StepList {
		return step.StepList{step.NewRunStep(title, "id", false, "", true)}
	}
	target := Target{
		Lifecycle: TargetLifecycle{
			Install: named("install"), Update: named("update"), Execute: named("execute"), Stop: named("stop"), Uninstall: named("uninstall"),
			Preinstalled: named("preinstalled"),
		},
		Methods: map[string]Method{"install": {Steps: named("custom")}},
	}

	assert.Equal(t, map[string]step.StepList{
		"lifecycle.install":   named("install"),
		"lifecycle.update":    named("update"),
		"lifecycle.execute":   named("execute"),
		"lifecycle.stop":      named("stop"),
		"lifecycle.uninstall": named("uninstall"),
		"methods.install":     named("custom"),
	}, target.StepsByField())
}
