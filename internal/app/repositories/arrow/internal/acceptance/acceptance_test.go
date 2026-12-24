package acceptance_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/acceptance"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

const (
	crowbar = domain.Namespace("github.com/char2cs/crowbar")
	jira    = domain.Namespace("github.com/acme/crowbar-jira@stable")
)

const (
	crowbarManifest = `schema: arrow@v0
metadata: {name: crowbar}
extensions:
  extension:
    label: Extension
    plural: Extensions
    install:
      fetch: https://github.com/*/*/releases/download/*/*.crowbar-ext
      run: ${PARENT_PATH}/crowbar ext install ./*.crowbar-ext
    uninstall:
      run: ${PARENT_PATH}/crowbar ext uninstall *
targets: {"*": {}}
`
	jiraDownload = "https://github.com/acme/crowbar-jira/releases/download/${REF}/jira.crowbar-ext"
	jiraExtends  = "schema: arrow@v0\nmetadata: {name: jira}\nextends: {arrow: github.com/char2cs/crowbar, type: extension}\n"
	jiraRuns     = `{type: run, command: "${PARENT_PATH}/crowbar ext install ./jira.crowbar-ext"}`
	jiraRemoves  = `uninstall: [{type: run, command: "${PARENT_PATH}/crowbar ext uninstall jira"}]`
)

func jiraWith(
	extras string,
	targetExtras string,
	install string,
) string {
	lifecycle := "lifecycle: {install: [" + install + "], " + jiraRemoves + "}"
	return jiraExtends + extras + "targets: {\"*\": {" + targetExtras + lifecycle + "}}\n"
}

func parsed(
	t *testing.T,
	written string,
) *domain.Arrow {
	t.Helper()
	arrow, err := manifold.New(time.Second, nil, 0).ParseArrow([]byte(written))
	require.NoError(t, err)
	return arrow
}

func parentThatRuns(
	namespace domain.Namespace,
	texts ...string,
) domain.Arrow {
	return domain.Arrow{Namespace: namespace, Extensions: []domain.ExtensionType{{
		Key: "theme", Rules: map[string]domain.StepRule{"install": {Run: texts}},
	}}}
}

func extensionThatRuns(
	commands ...string,
) *domain.Arrow {
	var steps step.StepList
	for _, command := range commands {
		steps = append(steps, step.NewRunStep("", command, false, "", true))
	}
	return &domain.Arrow{
		Extends: &domain.Extends{Arrow: crowbar, Type: "theme"},
		Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{Install: steps}}},
	}
}

func TestAcceptance_Check(
	t *testing.T,
) {
	refusedStep := func(index int, text string) extensionfit.Problem {
		return extensionfit.Problem{Rule: extensionfit.RuleStepNotAllowed, Method: "install", Step: &index, Text: text}
	}
	testCases := []struct {
		name    string
		rows    []domain.Arrow
		current *domain.Arrow
		brought *domain.Arrow
		want    []extensionfit.Problem
	}{
		{name: "a whole arrow", brought: &domain.Arrow{}},
		{name: "the parent is not in the library", brought: extensionThatRuns("id")},
		{name: "the parent accepts it", rows: []domain.Arrow{parentThatRuns(crowbar+"@stable", "add *")}, brought: extensionThatRuns("add x")},
		{
			name:    "the parent does not accept it",
			rows:    []domain.Arrow{parentThatRuns(crowbar+"@stable", "add *")},
			brought: extensionThatRuns("id"),
			want:    []extensionfit.Problem{refusedStep(0, "id")},
		},
		{
			name:    "one of two versions accepts it",
			rows:    []domain.Arrow{parentThatRuns(crowbar + "@nightly"), parentThatRuns(crowbar+"@stable", "add *")},
			brought: extensionThatRuns("add x"),
		},
		{
			name:    "no version accepts it, the nearest one is named",
			rows:    []domain.Arrow{parentThatRuns(crowbar + "@nightly"), parentThatRuns(crowbar+"@stable", "add *")},
			brought: extensionThatRuns("add x", "id"),
			want:    []extensionfit.Problem{refusedStep(1, "id")},
		},
		{
			name:    "a new manifest that extends nothing any more",
			rows:    []domain.Arrow{parentThatRuns(crowbar + "@stable")},
			current: extensionThatRuns(),
			brought: &domain.Arrow{},
			want:    []extensionfit.Problem{{Rule: extensionfit.RuleOtherParent}, {Rule: extensionfit.RuleUnknownType}},
		},
		{
			name:    "a whole arrow that becomes an extension",
			rows:    []domain.Arrow{parentThatRuns(crowbar + "@stable")},
			current: &domain.Arrow{},
			brought: extensionThatRuns("id"),
			want:    []extensionfit.Problem{refusedStep(0, "id")},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := acceptance.New(library{rows: tc.rows}, domain.OSLinuxAMD64).Check(t.Context(), jira, tc.current, tc.brought)

			assert.Equal(t, refusalOf(tc.want), err)
		})
	}
}

func refusalOf(
	problems []extensionfit.Problem,
) error {
	if len(problems) == 0 {
		return nil
	}
	return apperrors.NewExtensionNotAccepted(jira, problems)
}

func TestAcceptance_Check_LibraryNotRead(
	t *testing.T,
) {
	err := acceptance.New(library{err: assert.AnError}, domain.OSLinuxAMD64).Check(t.Context(), jira, nil, extensionThatRuns())

	require.ErrorIs(t, err, assert.AnError)
}

func TestAcceptance_Check_Manifests(
	t *testing.T,
) {
	const fetch = `{type: fetch, url: "` + jiraDownload + `", to: "./jira.crowbar-ext"}`
	testCases := []struct {
		name    string
		written string
		want    []string
	}{
		{name: "an extension", written: jiraWith("", "", fetch+", "+jiraRuns)},
		{name: "a port", written: jiraWith("netbridge: [{name: PORT, protocol: tcp}]\n", "", fetch), want: []string{extensionfit.RulePortsNotAllowed}},
		{name: "a tool", written: jiraWith("", "tools: [github.com/acme/tool], ", fetch), want: []string{extensionfit.RuleDependenciesNotAllowed}},
		{name: "a command after the command", written: jiraWith("", "", `{type: run, command: "${PARENT_PATH}/crowbar ext install ./jira.crowbar-ext; id"}`), want: []string{extensionfit.RuleStepNotAllowed}},
	}
	parent := parsed(t, crowbarManifest)
	parent.Namespace = crowbar + "@stable"
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			extension := parsed(t, tc.written)

			problems := extensionfit.ExtensionFit(*parent, *extension, domain.OSLinuxAMD64)
			err := acceptance.New(library{rows: []domain.Arrow{*parent}}, domain.OSLinuxAMD64).Check(t.Context(), jira, nil, extension)

			assert.Equal(t, tc.want, rulesOf(problems))
			assert.Equal(t, tc.want != nil, err != nil)
		})
	}
}

func rulesOf(
	problems []extensionfit.Problem,
) (rules []string) {
	for _, problem := range problems {
		rules = append(rules, problem.Rule)
	}
	return rules
}
