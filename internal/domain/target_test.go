package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestTarget_Startable(
	t *testing.T,
) {
	run := step.StepList{step.NewRunStep("Start", "true", false, "", true)}
	testCases := []struct {
		name   string
		target Target
		want   bool
	}{
		{name: "execute with steps", target: Target{Lifecycle: TargetLifecycle{Execute: run}}, want: true},
		{name: "execute without steps", target: Target{Lifecycle: TargetLifecycle{Execute: step.StepList{}}}},
		{name: "no execute", target: Target{Lifecycle: TargetLifecycle{Install: run, Uninstall: run}}},
		{name: "a method of its own", target: Target{Methods: map[string]Method{"start": {Steps: run}}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.target.Startable())
		})
	}
}
