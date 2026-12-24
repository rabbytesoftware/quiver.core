package extensionfit_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const (
	crowbar      = domain.Namespace("github.com/char2cs/crowbar")
	addJira      = "${PARENT_PATH}/crowbar ext install ./jira.crowbar-ext"
	dropJira     = "${PARENT_PATH}/crowbar ext uninstall jira"
	jiraDownload = "https://github.com/acme/crowbar-jira/releases/download/${REF}/jira.crowbar-ext"
)

func parentAt(
	namespace domain.Namespace,
) domain.Arrow {
	install := domain.StepRule{
		Fetch: []string{"https://github.com/*/*/releases/download/*/*.crowbar-ext"},
		Run:   []string{"${PARENT_PATH}/crowbar ext install ./*.crowbar-ext"},
	}
	uninstall := domain.StepRule{Run: []string{"${PARENT_PATH}/crowbar ext uninstall *"}}
	return domain.Arrow{Namespace: namespace, Extensions: []domain.ExtensionType{
		{Key: "extension", Rules: map[string]domain.StepRule{"install": install, "uninstall": uninstall}},
		{
			Key: "server",
			Rules: map[string]domain.StepRule{
				"install":   install,
				"uninstall": uninstall,
				"update":    {Run: []string{"${PARENT_PATH}/crowbar ext update *"}},
				"execute":   {Run: []string{"${PARENT_PATH}/crowbar serve *"}},
				"stop":      {},
				"methods":   {Run: []string{"${PARENT_PATH}/crowbar ext sync *"}},
			},
			Allow: []allowance.Allowance{allowance.Ports, allowance.Dependencies},
		},
	}}
}

func jira(
	extensionType string,
	change func(
		extension *domain.Arrow,
		target *domain.Target,
	),
) domain.Arrow {
	extension := domain.Arrow{
		Namespace: "github.com/acme/crowbar-jira@stable",
		Extends:   &domain.Extends{Arrow: crowbar, Type: extensionType},
	}
	target := domain.Target{Lifecycle: domain.TargetLifecycle{
		Install:   step.StepList{fetchOf(jiraDownload, "./jira.crowbar-ext"), runOf(addJira)},
		Uninstall: step.StepList{runOf(dropJira)},
	}}
	change(&extension, &target)
	extension.Targets = map[domain.OS]domain.Target{domain.OSLinuxAMD64: target}
	return extension
}

func runOf(
	command string,
) step.RunStep {
	return step.NewRunStep("", command, false, "", true)
}

func fetchOf(
	url string,
	to string,
) step.FetchStep {
	return step.NewFetchStep("", url, to, "", "", true)
}

func about(
	rule string,
	method string,
	index int,
	text string,
) extensionfit.Problem {
	return extensionfit.Problem{Rule: rule, Method: method, Step: &index, Text: text}
}

func TestExtensionFit(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		kind   string
		parent domain.Namespace
		change func(
			extension *domain.Arrow,
			target *domain.Target,
		)
		want []extensionfit.Problem
	}{
		{name: "it fits", kind: "extension", parent: crowbar + "@stable", change: func(*domain.Arrow, *domain.Target) {}},
		{
			name:   "a fork with the same types",
			kind:   "extension",
			parent: "github.com/fork/crowbar@stable",
			change: func(*domain.Arrow, *domain.Target) {},
			want:   []extensionfit.Problem{{Rule: extensionfit.RuleOtherParent}},
		},
		{
			name:   "it extends nothing",
			kind:   "extension",
			parent: crowbar,
			change: func(extension *domain.Arrow, _ *domain.Target) { extension.Extends = nil },
			want:   []extensionfit.Problem{{Rule: extensionfit.RuleOtherParent}, {Rule: extensionfit.RuleUnknownType}},
		},
		{
			name:   "a type the parent does not have",
			kind:   "theme",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Lifecycle.Install = step.StepList{fetchOf(jiraDownload, "/etc/jira")}
			},
			want: []extensionfit.Problem{
				about(extensionfit.RuleOutsideFolder, "install", 0, "/etc/jira"),
				{Rule: extensionfit.RuleUnknownType},
			},
		},
		{
			name:   "everything a whole arrow may not have",
			kind:   "extension",
			parent: crowbar,
			change: func(extension *domain.Arrow, target *domain.Target) {
				extension.Variables = []domain.Variable{{Name: "TOKEN"}}
				extension.Extensions = []domain.ExtensionType{{Key: "theme"}}
				extension.Netbridge = []netbridge.PortDef{{Name: "PORT"}}
				target.Expose.CLI = []domain.ExposeEntry{{Name: "jira"}}
				target.Tools = []domain.DependencyEdge{{Namespace: "github.com/acme/tool"}}
				target.Lifecycle.Preinstalled = step.StepList{runOf("id")}
			},
			want: []extensionfit.Problem{
				{Rule: extensionfit.RuleVariablesNotAllowed},
				{Rule: extensionfit.RuleExtensionsNotAllowed},
				{Rule: extensionfit.RuleExposeNotAllowed},
				{Rule: extensionfit.RuleMethodNotAllowed, Method: "preinstalled"},
				{Rule: extensionfit.RulePortsNotAllowed},
				{Rule: extensionfit.RuleDependenciesNotAllowed},
			},
		},
		{
			name:   "a service it needs",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Services = []domain.DependencyEdge{{Namespace: "github.com/acme/database"}}
			},
			want: []extensionfit.Problem{{Rule: extensionfit.RuleDependenciesNotAllowed}},
		},
		{
			name:   "ports, dependencies and methods the type allows",
			kind:   "server",
			parent: crowbar,
			change: func(extension *domain.Arrow, target *domain.Target) {
				extension.Netbridge = []netbridge.PortDef{{Name: "PORT"}}
				target.Tools = []domain.DependencyEdge{{Namespace: "github.com/acme/tool"}}
				target.Services = []domain.DependencyEdge{{Namespace: "github.com/acme/database"}}
				target.Lifecycle.Update = step.StepList{step.NewExtractStep("", "./a-${PORT}", "./b", "", true), runOf("${PARENT_PATH}/crowbar ext update jira")}
				target.Lifecycle.Execute = step.StepList{runOf("${PARENT_PATH}/crowbar serve ${PORT}")}
				target.Lifecycle.Stop = step.StepList{step.NewSignalStep("", step.SignalKindGraceful, "", true)}
				target.Methods = map[string]domain.Method{"sync": {Steps: step.StepList{runOf("${PARENT_PATH}/crowbar ext sync jira")}}}
			},
		},
		{
			name:   "a port whose name holds a command",
			kind:   "server",
			parent: crowbar,
			change: func(extension *domain.Arrow, target *domain.Target) {
				extension.Netbridge = []netbridge.PortDef{{Name: "x"}, {Name: "y"}, {Name: "x}; id; ${y"}}
				target.Lifecycle.Execute = step.StepList{runOf("${PARENT_PATH}/crowbar serve ${x}; id; ${y}")}
			},
			want: []extensionfit.Problem{
				{Rule: extensionfit.RulePortsNotAllowed},
				about(extensionfit.RuleStepNotAllowed, "execute", 0, "${PARENT_PATH}/crowbar serve ${x}; id; ${y}"),
			},
		},
		{
			name:   "a port named like the folder of the parent",
			kind:   "server",
			parent: crowbar,
			change: func(extension *domain.Arrow, target *domain.Target) {
				extension.Netbridge = []netbridge.PortDef{{Name: "PARENT_PATH", Default: 27015}}
				target.Lifecycle.Install = step.StepList{fetchOf(jiraDownload, "${PARENT_PATH}/crowbar"), runOf(addJira)}
			},
			want: []extensionfit.Problem{
				{Rule: extensionfit.RulePortsNotAllowed},
				about(extensionfit.RuleOutsideFolder, "install", 0, "${PARENT_PATH}/crowbar"),
			},
		},
		{
			name:   "methods the type does not list",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Lifecycle.Execute = step.StepList{runOf("id")}
				target.Lifecycle.Stop = step.StepList{step.NewSignalStep("", step.SignalKindGraceful, "", true)}
				target.Methods = map[string]domain.Method{"sync": {Steps: step.StepList{runOf("id")}}}
			},
			want: []extensionfit.Problem{
				{Rule: extensionfit.RuleMethodNotAllowed, Method: "execute"},
				{Rule: extensionfit.RuleMethodNotAllowed, Method: "stop"},
				{Rule: extensionfit.RuleMethodNotAllowed, Method: "sync"},
			},
		},
		{
			name:   "a custom method named like a method the type lists",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Methods = map[string]domain.Method{"install": {Steps: step.StepList{runOf(addJira)}}}
			},
			want: []extensionfit.Problem{{Rule: extensionfit.RuleMethodNotAllowed, Method: "install"}},
		},
		{
			name:   "an update follows the entry of the install",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Lifecycle.Update = step.StepList{runOf(addJira), runOf(dropJira)}
			},
			want: []extensionfit.Problem{about(extensionfit.RuleStepNotAllowed, "update", 1, dropJira)},
		},
		{
			name:   "an update with an entry of its own does not follow the install",
			kind:   "server",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Lifecycle.Update = step.StepList{runOf(addJira)}
			},
			want: []extensionfit.Problem{about(extensionfit.RuleStepNotAllowed, "update", 0, addJira)},
		},
		{
			name:   "steps without a text for their kind",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Lifecycle.Uninstall = step.StepList{
					fetchOf(jiraDownload, "./jira.crowbar-ext"),
					step.NewExtractStep("", "./a", "./b", "", true),
					step.NewPortableStep("", "./a", "./b", "", true),
					step.NewSignalStep("", step.SignalKindGraceful, "", true),
				}
			},
			want: []extensionfit.Problem{about(extensionfit.RuleStepNotAllowed, "uninstall", 0, jiraDownload)},
		},
		{
			name:   "every problem of a step",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				target.Lifecycle.Install = step.StepList{
					fetchOf("https://example.com/jira", "../jira"),
					step.NewRunStep("", "id", true, "", true).WithUI(step.UIOptions{Static: "web"}),
				}
			},
			want: []extensionfit.Problem{
				about(extensionfit.RuleOutsideFolder, "install", 0, "../jira"),
				about(extensionfit.RuleElevatedNotAllowed, "install", 1, "id"),
				about(extensionfit.RuleUINotAllowed, "install", 1, "id"),
				about(extensionfit.RuleStepNotAllowed, "install", 0, "https://example.com/jira"),
				about(extensionfit.RuleStepNotAllowed, "install", 1, "id"),
			},
		},
		{
			name:   "a text for this platform is the one that counts",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				run := runOf(addJira)
				run.Command.OSArch = map[string]string{"linux/amd64": "id"}
				target.Lifecycle.Install = step.StepList{run}
			},
			want: []extensionfit.Problem{about(extensionfit.RuleStepNotAllowed, "install", 0, "id")},
		},
		{
			name:   "a text for another platform does not count",
			kind:   "extension",
			parent: crowbar,
			change: func(_ *domain.Arrow, target *domain.Target) {
				run := runOf(addJira)
				run.Command.OSArch = map[string]string{"windows/amd64": "id"}
				target.Lifecycle.Install = step.StepList{run}
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := extensionfit.ExtensionFit(parentAt(tc.parent), jira(tc.kind, tc.change), domain.OSLinuxAMD64)

			assert.Equal(t, tc.want, got)
		})
	}
}

func TestExtensionFit_AnotherPlatform_ReadsNoStep(
	t *testing.T,
) {
	extension := jira("extension", func(_ *domain.Arrow, target *domain.Target) {
		target.Lifecycle.Install = step.StepList{runOf("id")}
	})

	assert.Empty(t, extensionfit.ExtensionFit(parentAt(crowbar), extension, domain.OSWindowsAMD64))
}
