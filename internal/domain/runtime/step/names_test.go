package step

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStepsOfNames(
	t *testing.T,
) {
	testCases := []struct {
		step  Step
		kind  StepType
		title string
	}{
		{NewYieldStep(), StepTypeYield, "Set the exposed names aside"},
		{NewRegainStep([]string{"/apps/app"}), StepTypeRegain, "Take the exposed names back"},
	}
	for _, tc := range testCases {
		t.Run(string(tc.kind), func(t *testing.T) {
			assert.Equal(t, tc.kind, tc.step.Type())
			assert.Equal(t, tc.title, tc.step.Title())
			assert.True(t, tc.step.ExitOnFailure())
			assert.Equal(t, tc.step, tc.step.Resolve("linux/amd64"))
		})
	}
	assert.Equal(t, []string{"/apps/app"}, NewRegainStep([]string{"/apps/app"}).From)
}
