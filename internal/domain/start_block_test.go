package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestArrow_StartBlock(
	t *testing.T,
) {
	program := step.NewRunStep("Start", "tool serve", false, "", true)
	app := step.NewRunStep("Start", `exec "${ARROW_APP}"`, false, "", true)
	appIfItCan := step.NewRunStep("Open", `exec "${ARROW_APP}"`, false, "", false)
	testCases := []struct {
		name      string
		targets   map[OS]Target
		appPlaced *bool
		want      StartBlock
	}{
		{name: "no targets", want: StartBlockNoTarget},
		{name: "made for another machine", targets: map[OS]Target{OSWindowsAMD64: executing(program)}, want: StartBlockNoTarget},
		{name: "starts on another machine only", targets: map[OS]Target{OSLinuxAMD64: {}, OSWindowsAMD64: executing(program)}, want: StartBlockNoSteps},
		{name: "an execute without steps", targets: map[OS]Target{OSLinuxAMD64: executing()}, want: StartBlockNoSteps},
		{name: "a program", targets: map[OS]Target{OSLinuxAMD64: executing(program)}},
		{name: "a program of an arrow without an app", targets: map[OS]Target{OSLinuxAMD64: executing(program)}, appPlaced: new(false)},
		{name: "an app nobody knows about", targets: map[OS]Target{OSLinuxAMD64: executing(app)}},
		{name: "an app that was placed", targets: map[OS]Target{OSLinuxAMD64: executing(app)}, appPlaced: new(true)},
		{name: "an app that wasn't placed", targets: map[OS]Target{OSLinuxAMD64: executing(app)}, appPlaced: new(false), want: StartBlockNoApp},
		{name: "an app after a program", targets: map[OS]Target{OSLinuxAMD64: executing(program, app)}, appPlaced: new(false), want: StartBlockNoApp},
		{name: "an app the start goes on without", targets: map[OS]Target{OSLinuxAMD64: executing(appIfItCan, program)}, appPlaced: new(false)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := Arrow{Targets: tc.targets, AppPlaced: tc.appPlaced}

			assert.Equal(t, tc.want, arrow.StartBlock(OSLinuxAMD64))
			assert.Equal(t, tc.want == StartBlockNone, arrow.Startable(OSLinuxAMD64))
		})
	}
}

func executing(
	steps ...step.Step,
) Target {
	return Target{Lifecycle: TargetLifecycle{Execute: steps}}
}
