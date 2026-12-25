package assembler

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	libraryTool = "github.com/acme/library.TOOL"
	addTool     = "./add ${" + libraryTool + "}"
)

func (h *household) assembler() Assembler {
	return New(h.getArrow, h.getArrow, h, h.vault, &mocks.Netbridge{}, nil, platform, h.parentOf)
}

func (h *household) released(
	ref string,
) {
	h.rows[mapsRow].Resolved = domain.Resolved{Ref: ref}
}

func (h *household) exports(
	tool string,
) {
	h.rows[libraryRow].Targets = map[domain.OS]domain.Target{platform: {Exports: map[string]string{"TOOL": tool}}}
}

func refusedAt(
	value string,
	method string,
	step int,
) error {
	return apperrors.NewExtensionNotAccepted(mapsRow, []extensionfit.Problem{
		{Rule: extensionfit.RuleValueNotPlain, Method: method, Step: &step, Text: value},
	})
}

func detailOf(
	err error,
) map[string]any {
	_, _, detail := apperrors.Describe(err)
	return detail
}

func TestExtensionRun_WhatIsFilledIn(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		command  string
		ref      string
		tool     string
		variable string
		want     string
		refusal  error
	}{
		{"a version", "./add ${REF}", "v1.2.0", "", "REF", "v1.2.0", nil},
		{"a second command in the version", "./add ${REF}", "v1;reboot", "", "REF", "", refusedAt("v1;reboot", "execute", 0)},
		{"a command inside the version", "./add ${REF}", "v$(reboot)", "", "REF", "", refusedAt("v$(reboot)", "execute", 0)},
		{"another command beside the version", "./add ${REF}", "v1&reboot", "", "REF", "", refusedAt("v1&reboot", "execute", 0)},
		{"a version nobody names", "./add x", "v1;reboot", "", "REF", "v1;reboot", nil},
		{"a name of the shell", "./add ${IFS}", "v1", "", "IFS", "", nil},
		{"a name with a default for the shell", "./add ${REF:-x}", "v1;reboot", "", "REF:-x", "", nil},
		{"the program of an app", "./add ${ARROW_APP}", "v1", "", "ARROW_APP", "", refusedAt("${ARROW_APP}", "execute", 0)},
		{"a tool in its own folder", addTool, "v1", "./bin/tool", libraryTool, serverFolder + "/bin/tool", nil},
		{"a tool that is a command", addTool, "v1", "./tool;reboot", libraryTool, "", refusedAt(serverFolder+"/tool;reboot", "execute", 0)},
		{"a tool that is an option", addTool, "v1", "--force", libraryTool, "", refusedAt("--force", "execute", 0)},
		{"a tool nobody names", "./add x", "v1", "--force", libraryTool, "--force", nil},
		{"the folder of the parent", "./add ${PARENT_PATH}", "v1", "", "PARENT_PATH", serverFolder, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHousehold()
			h.rows[mapsRow] = mapsWith(tc.command)
			h.released(tc.ref)
			h.exports(tc.tool)

			got, err := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodExecute})

			assert.Equal(t, tc.want, got.Variables[tc.variable])
			assert.Equal(t, tc.refusal == nil, err == nil)
			assert.Equal(t, detailOf(tc.refusal), detailOf(err))
		})
	}
}

func TestExtensionRun_APortWithoutANumber(
	t *testing.T,
) {
	h := newHousehold()
	h.rows[mapsRow] = mapsWith("./add ${GAME_PORT}")
	h.rows[mapsRow].Netbridge = []netbridge.PortDef{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP, Default: 25565}}
	h.rows[serverRow].Extensions[0].Allow = []allowance.Allowance{allowance.Dependencies, allowance.Ports}
	full := &mocks.Netbridge{ReserveErr: assert.AnError}
	built := New(h.getArrow, h.getArrow, h, h.vault, full, nil, platform, h.parentOf)

	_, err := built.Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodExecute})
	left, leavingErr := built.Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodUninstall})

	assert.Equal(t, detailOf(refusedAt("${GAME_PORT}", "execute", 0)), detailOf(err))
	require.NoError(t, leavingErr)
	assert.Equal(t, []domainRuntime.UnfilledStep{{Title: "add", Names: []string{"GAME_PORT"}}}, left.Unfilled)
}

const oddHome = "/Users/Ada Lovelace/github.com/acme/server@v1;x/namespaces/"

type homeVault struct {
	*mocks.Vault

	folder string
}

func (v *homeVault) WorkDirPath(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	if ns == anyArrow {
		return oddHome + ns.String(), nil
	}
	return oddHome + v.folder, nil
}

func (v *homeVault) WorkDir(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	return v.WorkDirPath(ctx, ns)
}

func TestExtensionRun_AFolder(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		folder  string
		isPlain bool
	}{
		{"a release", "github.com/acme/server@stable", true},
		{"a name Core escaped", "github.com/acme/server@feat%2Fnew", true},
		{"a second command", "github.com/acme/server@v1;reboot", false},
		{"a command inside", "github.com/acme/server@v$(reboot)", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assertFolder(t, tc.folder, "./add ${PARENT_PATH}", tc.isPlain)
			assertFolder(t, tc.folder, "./add ${INSTALL_PATH}", tc.isPlain)
			assertFolder(t, tc.folder, addTool, tc.isPlain)
		})
	}
}

func assertFolder(
	t *testing.T,
	folder string,
	command string,
	isPlain bool,
) {
	t.Helper()
	h := newHousehold()
	h.rows[mapsRow] = mapsWith(command)
	h.exports("./bin/tool")
	built := New(h.getArrow, h.getArrow, h, &homeVault{Vault: h.vault, folder: folder}, &mocks.Netbridge{}, nil, platform, h.parentOf)

	_, err := built.Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodExecute})
	left, leavingErr := built.Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodUninstall})

	require.NoError(t, leavingErr, command)
	assert.Equal(t, isPlain, err == nil, command)
	assert.Equal(t, isPlain, !errors.Is(err, apperrors.ErrExtensionNotAccepted), command)
	assert.Equal(t, isPlain, len(left.Unfilled) == 0, command)
}

func TestExtensionRun_EveryMethod(
	t *testing.T,
) {
	notAccepted, parentMissing := apperrors.ErrExtensionNotAccepted, apperrors.ErrExtensionParentMissing
	testCases := []struct {
		method       string
		wantTag      error
		wantOrphan   error
		wantStranded error
	}{
		{domain.MethodInstall, notAccepted, parentMissing, notAccepted},
		{domain.MethodUpdate, notAccepted, parentMissing, notAccepted},
		{domain.MethodExecute, notAccepted, parentMissing, notAccepted},
		{"backup", notAccepted, parentMissing, notAccepted},
		{domain.MethodStop, nil, nil, nil},
		{domain.MethodUninstall, nil, nil, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.method, func(t *testing.T) {
			withTag, orphan, stranded := newHousehold(), newHousehold(), newHousehold()
			withTag.released("v1;reboot")
			orphan.parent = ""
			stranded.rows[serverRow].Extensions = nil

			_, tagErr := withTag.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: tc.method})
			_, orphanErr := orphan.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: tc.method})
			_, strandedErr := stranded.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: tc.method})

			require.ErrorIs(t, tagErr, tc.wantTag)
			assert.ErrorIs(t, orphanErr, tc.wantOrphan)
			assert.ErrorIs(t, strandedErr, tc.wantStranded)
		})
	}
}

func TestExtensionRun_ANamespaceThatIsNotPlain(
	t *testing.T,
) {
	const starred = domain.Namespace("github.com/acme/maps@v1.*")
	testCases := []struct {
		name    string
		row     domain.Namespace
		command string
		want    error
	}{
		{"named and plain", mapsRow, "./add ${ARROW_NAMESPACE}", nil},
		{
			"named and not plain", starred, "./add ${ARROW_NAMESPACE}",
			apperrors.NewExtensionNotAccepted(starred, []extensionfit.Problem{
				{Rule: extensionfit.RuleValueNotPlain, Method: "install", Step: new(0), Text: starred.String()},
			}),
		},
		{"not named and not plain", starred, "./add x", nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHousehold()
			h.rows[tc.row] = mapsWith(tc.command)

			_, err := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: tc.row, Method: domain.MethodInstall})

			assert.Equal(t, tc.want == nil, err == nil)
			assert.Equal(t, detailOf(tc.want), detailOf(err))
		})
	}
}

func leavingSteps() domainStep.StepList {
	return domainStep.StepList{
		domainStep.NewRunStep("version", "./remove ${REF}", true, "1m", true),
		domainStep.NewSignalStep("signal", domainStep.SignalKindGraceful, "30s", false),
		domainStep.NewRunStep("both", "./remove ${REF} ${"+libraryTool+"}", false, "1m", false),
		domainStep.NewRunStep("folder", "rm ${PARENT_PATH}/maps", false, "1m", true),
		domainStep.NewExtractStep("unpack", "${REF}.zip", "old", "1m", true),
	}
}

func asWritten(
	step domainStep.Step,
	names ...string,
) domainStep.Step {
	return step.(domainStep.RunStep).LeavingAsWritten(names)
}

func TestExtensionRun_OneThatLeavesKeepsTheNameOfAValueTheShellReads(
	t *testing.T,
) {
	steps := leavingSteps()
	testCases := []struct {
		name string
		ref  string
		tool string
		want []domainStep.Step
		left []domainRuntime.UnfilledStep
	}{
		{"every value is plain", "v1", "./tool", steps, nil},
		{
			"the version isn't", "v1;reboot", "./tool",
			[]domainStep.Step{asWritten(steps[0], "REF"), steps[1], asWritten(steps[2], "REF"), steps[3], steps[4]},
			[]domainRuntime.UnfilledStep{{Title: "version", Names: []string{"REF"}}, {Title: "both", Names: []string{"REF"}}},
		},
		{
			"the tool isn't", "v1", "--force",
			[]domainStep.Step{steps[0], steps[1], asWritten(steps[2], libraryTool), steps[3], steps[4]},
			[]domainRuntime.UnfilledStep{{Title: "both", Names: []string{libraryTool}}},
		},
		{
			"neither is", "v1;reboot", "--force",
			[]domainStep.Step{asWritten(steps[0], "REF"), steps[1], asWritten(steps[2], "REF", libraryTool), steps[3], steps[4]},
			[]domainRuntime.UnfilledStep{{Title: "version", Names: []string{"REF"}}, {Title: "both", Names: []string{"REF", libraryTool}}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHousehold()
			target := h.rows[mapsRow].Targets[platform]
			target.Lifecycle = domain.TargetLifecycle{Stop: steps, Uninstall: steps}
			h.rows[mapsRow].Targets[platform] = target
			h.released(tc.ref)
			h.exports(tc.tool)

			stop, stopErr := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodStop})
			uninstall, uninstallErr := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodUninstall})

			require.NoError(t, stopErr)
			require.NoError(t, uninstallErr)
			assert.Equal(t, stop, uninstall)
			assert.Equal(t, tc.want, uninstall.Steps)
			assert.Equal(t, tc.left, uninstall.Unfilled)
			assert.Equal(t, tc.ref, uninstall.Variables[domain.VarRef])
		})
	}
}

func TestExtensionRun_OneThatLeavesWithoutAParentKeepsTheNameOfItsFolder(
	t *testing.T,
) {
	h := newHousehold()
	h.parent = ""
	h.rows[mapsRow] = mapsWith("rm ${PARENT_PATH}/maps")

	got, err := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodUninstall})

	require.NoError(t, err)
	assert.Equal(t, []domainStep.Step{asWritten(domainStep.NewRunStep("add", "rm ${PARENT_PATH}/maps", false, "", true), "PARENT_PATH")}, got.Steps)
	assert.Equal(t, []domainRuntime.UnfilledStep{{Title: "add", Names: []string{"PARENT_PATH"}}}, got.Unfilled)
}

func TestExtensionRun_AnUpdateIsJudgedByItsNewManifest(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		target *domain.Arrow
		ref    string
		want   error
	}{
		{"it fits", mapsWith("./add ${REF}"), "v2", nil},
		{"it asks for more", mapsWith("./erase"), "v2", apperrors.ErrExtensionNotAccepted},
		{"its tag is a command", mapsWith("./add ${REF}"), "v2;reboot", apperrors.ErrExtensionNotAccepted},
		{"it extends nothing any more", &domain.Arrow{Namespace: mapsRow, Targets: mapsWith("./add x").Targets}, "v2", apperrors.ErrExtensionNotAccepted},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newHousehold().assembler().Assemble(t.Context(), domainRuntime.RunOrder{
				Namespace: mapsRow, Method: domain.MethodUpdate, Manifest: tc.target, TargetRef: tc.ref,
			})

			assert.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.want == nil, err == nil)
		})
	}
}

func TestExtensionRun_AnOrdinaryArrowIsBuiltAsBefore(
	t *testing.T,
) {
	h := newHousehold()
	h.parent = ""
	ordinary := mapsWith("./add ${REF}")
	ordinary.Extends = nil
	h.rows[mapsRow] = ordinary
	h.released("v1;reboot")
	h.exports("--force")

	installed, err := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodExecute})
	require.NoError(t, err)
	updated, err := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodUpdate, Manifest: ordinary})
	require.NoError(t, err)

	want := map[string]string{
		"REF": "v1;reboot", "ARROW_NAMESPACE": mapsRow.String(), "PLATFORM": "linux/amd64",
		"WORKDIR": serverFolder, "INSTALL_PATH": serverFolder,
		"github.com/acme/library.INSTALL_PATH": serverFolder, libraryTool: "--force",
	}
	assert.Equal(t, want, installed.Variables)
	assert.Equal(t, want, updated.Variables)
}

func TestExtensionRun_WhatCannotBeReadIsNoRun(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		method   string
		change   func(h *household)
		manifest *domain.Arrow
	}{
		{"the row of an update", domain.MethodUpdate, func(h *household) { h.rowErr = errDisk }, &domain.Arrow{Targets: mapsWith("x").Targets}},
		{"the link of one that stops", domain.MethodStop, func(h *household) { h.parentErr = errDisk }, nil},
		{"the folder of one that starts", domain.MethodExecute, func(h *household) { h.vault.WorkDirErr = errDisk }, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHousehold()
			tc.change(h)

			_, err := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: tc.method, Manifest: tc.manifest})

			assert.ErrorIs(t, err, errDisk)
		})
	}
}

func TestExtensionRun_AStopByWhatTheRunRecordedKeepsTheNamesToo(
	t *testing.T,
) {
	h, steps := newHousehold(), leavingSteps()
	target := h.rows[mapsRow].Targets[platform]
	target.Lifecycle = domain.TargetLifecycle{Stop: steps}
	h.rows[mapsRow].Targets[platform] = target
	recorded := domainRuntime.Execution{WorkDir: "/srv/maps", Variables: map[string]string{
		domain.VarRef: "v1;reboot", domain.VarParentPath: "/srv/server", libraryTool: "./tool",
	}}

	stop, err := h.assembler().Assemble(t.Context(), domainRuntime.RunOrder{Namespace: mapsRow, Method: domain.MethodStop, Recorded: &recorded})

	require.NoError(t, err)
	assert.Equal(t, domainRuntime.ResolvedExecution{
		Steps:       []domainStep.Step{asWritten(steps[0], "REF"), steps[1], asWritten(steps[2], "REF"), steps[3], steps[4]},
		Variables:   recorded.Variables,
		AvailableIn: stop.AvailableIn,
		WorkDir:     recorded.WorkDir,
		Unfilled:    []domainRuntime.UnfilledStep{{Title: "version", Names: []string{"REF"}}, {Title: "both", Names: []string{"REF"}}},
	}, stop)
}
