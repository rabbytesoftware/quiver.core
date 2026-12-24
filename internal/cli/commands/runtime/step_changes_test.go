package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

func TestStepChanges_ShowsAStepWhenItsStatusChanged(
	t *testing.T,
) {
	shown := []component.Step(nil)
	steps := stepChanges{}

	steps.reportRun(nil, recording(&shown))
	steps.reportRun(&apidto.RunRecordDTO{Steps: []apidto.StepProgressDTO{{Title: "Unpack", Status: "running"}, {Index: 1}}}, recording(&shown))
	steps.reportRun(&apidto.RunRecordDTO{Steps: []apidto.StepProgressDTO{{Title: "Unpack", Status: "running"}}}, recording(&shown))
	steps.report([]apidto.StepProgressDTO{{Title: "Unpack", Status: "success"}, {Index: 1, Status: "failed"}}, recording(&shown))

	assert.Equal(t, []component.Step{
		{Name: "Unpack", State: component.StepRunning},
		{Name: "Unpack", State: component.StepDone},
		{Name: lifecycle.UntitledStep, State: component.StepFailed},
	}, shown)
}
