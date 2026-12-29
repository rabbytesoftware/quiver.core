package extensionlimits_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionlimits"
)

func everythingForbidden() domain.Arrow {
	elevated := step.NewRunStep("", "id", true, "", true).WithUI(step.UIOptions{Static: "web"})
	return domain.Arrow{
		Variables: []domain.Variable{{Name: "TOKEN"}},
		Extending: domain.Extending{Extensions: []domain.ExtensionType{{Key: "theme"}}},
		Netbridge: []netbridge.PortDef{{Name: "WEB"}, {Name: "x}; id"}, {Name: "PARENT_PATH"}},
		Targets: map[domain.OS]domain.Target{
			domain.OSWindowsARM64: {Lifecycle: domain.TargetLifecycle{Install: step.StepList{elevated}}},
			domain.OSLinuxAMD64: {
				Expose: domain.Expose{CLI: []domain.ExposeEntry{{Name: "a", Path: "auto"}}},
				Lifecycle: domain.TargetLifecycle{
					Preinstalled: step.StepList{step.NewRunStep("", "id", false, "", true)},
				},
				Methods: map[string]domain.Method{"sync": {Steps: step.StepList{step.NewRunStep("", "id", false, "", true), elevated}}},
			},
		},
	}
}

func TestExtensionLimits_NamesEveryProblem(
	t *testing.T,
) {
	const never = "no extension may have this"
	extension := everythingForbidden()
	extension.Extends = &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}

	assert.Equal(t, aerrors.RuleErrors{
		{Field: "variables", Rule: "variables_not_allowed", Message: never},
		{Field: "extensions", Rule: "extensions_not_allowed", Message: never},
		{Field: "netbridge[1].name", Rule: "ports_not_allowed", Message: never},
		{Field: "netbridge[2].name", Rule: "ports_not_allowed", Message: never},
		{Field: "targets[linux/amd64].expose", Rule: "expose_not_allowed", Message: never},
		{Field: "targets[linux/amd64].lifecycle.preinstalled", Rule: "method_not_allowed", Message: never},
		{Field: "targets[linux/amd64].methods.sync[1].elevated", Rule: "elevated_not_allowed", Message: never},
		{Field: "targets[linux/amd64].methods.sync[1].ui", Rule: "ui_not_allowed", Message: never},
		{Field: "targets[windows/arm64].lifecycle.install[0].elevated", Rule: "elevated_not_allowed", Message: never},
		{Field: "targets[windows/arm64].lifecycle.install[0].ui", Rule: "ui_not_allowed", Message: never},
	}, extensionlimits.ExtensionLimits(&extension))
}

func TestExtensionLimits_AnyOtherArrow_MayHaveAll(
	t *testing.T,
) {
	arrow := everythingForbidden()

	assert.Empty(t, extensionlimits.ExtensionLimits(&arrow))
}

func TestExtensionLimits_PathsStayInTheOwnFolder(
	t *testing.T,
) {
	leaves := func(field, path string) aerrors.RuleErrors {
		return aerrors.RuleErrors{{
			Field:   "targets[linux/amd64].lifecycle.install[0]." + field,
			Rule:    "outside_folder",
			Message: `path "` + path + `" leaves the folder of the extension`,
		}}
	}
	testCases := []struct {
		name string
		step step.Step
		want aerrors.RuleErrors
	}{
		{name: "a download with its own port", step: step.NewFetchStep("", "https://a/b", "./b-${WEB}-${REF}", "", "", true)},
		{name: "a download outside", step: step.NewFetchStep("", "https://a/b", "/b", "", "", true), want: leaves("to", "/b")},
		{name: "an archive from outside", step: step.NewExtractStep("", "../a", "./b", "", true), want: leaves("from", "../a")},
		{name: "an app outside", step: step.NewPortableStep("", "./a", "../b", "", true), want: leaves("to", "../b")},
		{name: "a signal", step: step.NewSignalStep("", step.SignalKindGraceful, "", true)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			extension := domain.Arrow{
				Extending: domain.Extending{Extends: &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}},
				Netbridge: []netbridge.PortDef{{Name: "WEB"}},
				Targets: map[domain.OS]domain.Target{
					domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{Install: step.StepList{tc.step}}},
				},
			}

			assert.Equal(t, tc.want, extensionlimits.ExtensionLimits(&extension))
		})
	}
}
