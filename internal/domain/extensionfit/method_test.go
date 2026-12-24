package extensionfit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestMethodsOf(
	t *testing.T,
) {
	run := func(command string) step.StepList {
		return step.StepList{step.NewRunStep("", command, false, "", true)}
	}

	got := methodsOf(domain.Target{
		Lifecycle: domain.TargetLifecycle{Uninstall: run("drop"), Install: run("add"), Preinstalled: run("look")},
		Methods:   map[string]domain.Method{"sync": {Steps: run("sync")}, "install": {}},
	})

	assert.Equal(t, []method{
		{name: "install", rule: "install", steps: run("add")},
		{name: "uninstall", rule: "uninstall", steps: run("drop")},
		{name: "install", rule: "methods"},
		{name: "sync", rule: "methods", steps: run("sync")},
	}, got)
}
