package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestOpensApp(
	t *testing.T,
) {
	onWindows := step.NewRunStep("Start", "true", false, "", true)
	onWindows.Command.OSArch = map[string]string{string(OSWindowsAMD64): `"${ARROW_APP}"`}
	testCases := []struct {
		name string
		step step.Step
		host OS
		want bool
	}{
		{name: "a run of the app", step: step.NewRunStep("Start", `exec "${ARROW_APP}"`, false, "", true), host: OSLinuxAMD64, want: true},
		{name: "a run of something else", step: step.NewRunStep("Start", "tool serve", false, "", true), host: OSLinuxAMD64},
		{name: "a run of the app on this machine", step: onWindows, host: OSWindowsAMD64, want: true},
		{name: "a run of the app on another machine", step: onWindows, host: OSLinuxAMD64},
		{name: "a step that runs nothing", step: step.NewUnexposeStep(), host: OSLinuxAMD64},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, OpensApp(tc.step, tc.host))
		})
	}
}
