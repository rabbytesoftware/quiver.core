package stepreferences_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/domain/stepreferences"
)

func TestStepReferences(
	t *testing.T,
) {
	perPlatform := step.NewRunStep("per platform", "", false, "1m", true)
	perPlatform.Command = step.Overrideable[string]{
		Default: "${LINUX_ONLY}",
		OSArch:  map[string]string{"windows/amd64": "${WINDOWS_ONLY}"},
	}
	tests := []struct {
		name  string
		steps []step.Step
		want  map[string]struct{}
	}{
		{name: "no steps", want: map[string]struct{}{}},
		{
			name:  "command",
			steps: []step.Step{step.NewRunStep("move", `mv ./x "${TARGET_PATH}"`, false, "1m", true)},
			want:  map[string]struct{}{"TARGET_PATH": {}},
		},
		{
			name:  "a name in the default of the shell",
			steps: []step.Step{step.NewRunStep("clear", `echo "${CACHE:-${TOKEN}}/x" ${REF:-x}`, false, "1m", true)},
			want:  map[string]struct{}{"CACHE:-${TOKEN": {}, "REF:-x": {}},
		},
		{
			name:  "fetch names its url, destination and checksum",
			steps: []step.Step{step.NewFetchStep("get", "${ASSET_URL}", "${WORKDIR}/x", "${ASSET_SUM}", "5m", true)},
			want:  map[string]struct{}{"ASSET_URL": {}, "WORKDIR": {}, "ASSET_SUM": {}},
		},
		{
			name:  "extract",
			steps: []step.Step{step.NewExtractStep("unpack", "${ARCHIVE_PATH}", "${DEST_DIR}", "5m", true)},
			want:  map[string]struct{}{"ARCHIVE_PATH": {}, "DEST_DIR": {}},
		},
		{
			name:  "portable",
			steps: []step.Step{step.NewPortableStep("place", "${ARCHIVE_PATH}", "${DEST_DIR}", "5m", true)},
			want:  map[string]struct{}{"ARCHIVE_PATH": {}, "DEST_DIR": {}},
		},
		{
			name:  "every platform's text",
			steps: []step.Step{perPlatform},
			want:  map[string]struct{}{"LINUX_ONLY": {}, "WINDOWS_ONLY": {}},
		},
		{
			name: "steps without text",
			steps: []step.Step{
				step.NewDependenciesStep("dependencies"),
				step.NewSignalStep("stop", step.SignalKindGraceful, "30s", false),
			},
			want: map[string]struct{}{},
		},
		{
			name: "text that is not a reference",
			steps: []step.Step{
				step.NewRunStep("empty", "a ${} b ${FIRST} $PLAIN ${SECOND}${THIRD}", false, "1m", true),
				step.NewRunStep("open", "c ${NEVER_CLOSED", false, "1m", true),
			},
			want: map[string]struct{}{"FIRST": {}, "SECOND": {}, "THIRD": {}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, stepreferences.StepReferences(tt.steps))
		})
	}
}

func TestInnermostReferences(
	t *testing.T,
) {
	tests := []struct {
		name    string
		command string
		want    map[string]struct{}
	}{
		{"no name", "echo ${}", map[string]struct{}{}},
		{"a name of its own", "echo ${A}", map[string]struct{}{"A": {}}},
		{"in a default", "echo ${A:-${B}} ${C}", map[string]struct{}{"B": {}, "C": {}}},
		{"in a default of a default", `echo "${A:-${B:-${C}}}/x" ${D:-x}`, map[string]struct{}{"C": {}, "D:-x": {}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			steps := []step.Step{step.NewRunStep("clear", tt.command, false, "1m", true)}

			assert.Equal(t, tt.want, stepreferences.InnermostReferences(steps))
		})
	}
}
