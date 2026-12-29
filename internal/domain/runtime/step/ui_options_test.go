package step_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestOpensSurface_OnlyARunStepWithAnInterface(
	t *testing.T,
) {
	run := step.NewRunStep("serve", "./serve", false, "", true)
	testCases := []struct {
		name string
		step step.Step
		want bool
	}{
		{"run with an interface", run.WithUI(step.UIOptions{}), true},
		{"run without one", run, false},
		{"another kind", step.NewSignalStep("stop", step.SignalKindGraceful, "5s", true), false},
		{"no step", nil, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, step.OpensSurface(tc.step))
		})
	}
}
