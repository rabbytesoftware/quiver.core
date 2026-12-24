package extensionfit

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func startsHere(
	path string,
) bool {
	return strings.HasPrefix(path, "./")
}

func startsAlike(
	text string,
	written string,
) bool {
	return strings.HasPrefix(written, strings.TrimSuffix(text, "*"))
}

func TestNeverAllowed(
	t *testing.T,
) {
	testCases := []struct {
		name string
		in   step.Step
		want []Problem
	}{
		{name: "a command", in: step.NewRunStep("", "add", false, "", true)},
		{
			name: "a command with more rights and a window",
			in:   step.NewRunStep("", "add", true, "", true).WithUI(step.UIOptions{Static: "web"}),
			want: []Problem{{Rule: RuleElevatedNotAllowed, Text: "add"}, {Rule: RuleUINotAllowed, Text: "add"}},
		},
		{name: "a download into the folder", in: step.NewFetchStep("", "https://a", "./a", "", "", true)},
		{
			name: "a download outside the folder",
			in:   step.NewFetchStep("", "https://a", "../a", "", "", true),
			want: []Problem{{Rule: RuleOutsideFolder, Text: "../a"}},
		},
		{
			name: "an archive from and to other folders",
			in:   step.NewExtractStep("", "/a", "../b", "", true),
			want: []Problem{{Rule: RuleOutsideFolder, Text: "/a"}, {Rule: RuleOutsideFolder, Text: "../b"}},
		},
		{
			name: "an app into the folder of the parent",
			in:   step.NewPortableStep("", "./a", "${PARENT_PATH}/b", "", true),
			want: []Problem{{Rule: RuleOutsideFolder, Text: "${PARENT_PATH}/b"}},
		},
		{name: "a signal", in: step.NewSignalStep("", step.SignalKindGraceful, "", true)},
		{
			name: "a step Core adds itself",
			in:   step.NewExposeStep("cli", "jira", "auto"),
			want: []Problem{{Rule: RuleStepNotAllowed, Text: "Expose cli jira"}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, neverAllowed(tc.in, startsHere))
		})
	}
}

func TestWithoutText(
	t *testing.T,
) {
	rule := domain.StepRule{Fetch: []string{"https://a/*", "https://b/*"}, Run: []string{"add *"}}
	testCases := []struct {
		name string
		in   step.Step
		rule domain.StepRule
		want []Problem
	}{
		{name: "a command that fits", in: step.NewRunStep("", "add x", false, "", true), rule: rule},
		{
			name: "a command that does not fit",
			in:   step.NewRunStep("", "drop x", false, "", true),
			rule: rule,
			want: []Problem{{Rule: RuleStepNotAllowed, Text: "drop x"}},
		},
		{
			name: "a command without any text",
			in:   step.NewRunStep("", "add x", false, "", true),
			rule: domain.StepRule{Fetch: rule.Fetch},
			want: []Problem{{Rule: RuleStepNotAllowed, Text: "add x"}},
		},
		{name: "a download that fits the second text", in: step.NewFetchStep("", "https://b/x", "", "", "", true), rule: rule},
		{
			name: "a download without any text",
			in:   step.NewFetchStep("", "https://a/x", "", "", "", true),
			rule: domain.StepRule{Run: rule.Run},
			want: []Problem{{Rule: RuleStepNotAllowed, Text: "https://a/x"}},
		},
		{name: "an archive needs no text", in: step.NewExtractStep("", "a", "b", "", true)},
		{name: "an app needs no text", in: step.NewPortableStep("", "a", "b", "", true)},
		{name: "a signal needs no text", in: step.NewSignalStep("", step.SignalKindGraceful, "", true)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, withoutText(tc.in, tc.rule, startsAlike))
		})
	}
}
