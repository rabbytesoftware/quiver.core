package assembler_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func servingArrow(
	command string,
) *domain.Arrow {
	arrow := testArrowWithInstall()
	arrow.Netbridge = []netbridge.PortDef{{Name: "PORT", Protocol: netbridge.ProtocolTCP, Required: true}}
	arrow.Targets[testOs()] = domain.Target{Lifecycle: domain.TargetLifecycle{
		Install: domainStep.StepList{domainStep.NewRunStep("install", command, false, "", true)},
	}}
	return arrow
}

func TestAssemble_ClaimingNothing_TakesNoPortAndMakesNoFolder(
	t *testing.T,
) {
	root := t.TempDir()
	v, err := vault.New(filepath.Join(root, "vault"), filepath.Join(root, "namespaces"), time.Hour)
	require.NoError(t, err)
	ports := &mocks.Netbridge{HandOut: map[string]int{"PORT": 4000}}
	arrow := servingArrow("echo ${PORT}")
	asm := assembler.New(finding(arrow), finding(arrow), newTestAsynxRuntime(t), v, ports, nil, testOs(), withoutParent)

	preview, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil, assembler.ClaimingNothing())

	require.NoError(t, err)
	assert.Empty(t, ports.Requests())
	assert.NoDirExists(t, preview.WorkDir)

	run, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil)
	require.NoError(t, err)
	assert.Len(t, ports.Requests(), 1)
	assert.DirExists(t, run.WorkDir)
	assert.Equal(t, preview.WorkDir, run.WorkDir)
	assert.Equal(t, preview.Steps, run.Steps)
	preview.Variables["PORT"] = "4000"
	assert.Equal(t, run.Variables, preview.Variables)
}

func TestAssemble_ClaimingNothing_WithoutAVault(
	t *testing.T,
) {
	arrow := testArrowWithInstall()
	asm := assembler.New(finding(arrow), finding(arrow), newTestAsynxRuntime(t), nil, nil, nil, testOs(), withoutParent)

	preview, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil, assembler.ClaimingNothing())

	require.NoError(t, err)
	assert.Empty(t, preview.WorkDir)
}

func TestAssemble_WithManifest_ReadsItInsteadOfTheRow(
	t *testing.T,
) {
	installed, target := testArrowWithInstall(), servingArrow("echo target")
	target.Resolved = domain.Resolved{Ref: "v2.0.0"}
	base := assembler.New(finding(installed), finding(installed), newTestAsynxRuntime(t), nil, &mocks.Netbridge{}, nil, testOs(), withoutParent)
	asm := assembler.NewPlanned(base, finding(nil), opensGamePort, testOs())

	got, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil, assembler.WithManifest(target))

	require.NoError(t, err)
	want := target.Targets[testOs()].Lifecycle.Install
	assert.Equal(t, []domainStep.Step(want), got.Steps[len(got.Steps)-len(want):])
	assert.Equal(t, "v2.0.0", got.Variables[domain.VarRef])
}

func TestAssemble_WorkDirCollision_IsReportedByAPreviewToo(
	t *testing.T,
) {
	arrow := testArrowWithInstall()
	asm := assembler.New(finding(arrow), finding(arrow), newTestAsynxRuntime(t), &mocks.Vault{WorkDirErr: vault.ErrWorkDirCollision}, nil, nil, testOs(), withoutParent)

	_, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil, assembler.ClaimingNothing())

	require.ErrorIs(t, err, apperrors.ErrAlreadyExists)
}

func TestWithTargetRef(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ref  string
		want string
	}{
		{name: "the target of an update", ref: "v1.3.0", want: "v1.3.0"},
		{name: "none", want: "v1.2.0"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := testArrowWithInstall()
			arrow.Resolved = domain.Resolved{Ref: "v1.2.0", Commit: "abc"}
			asm := assembler.New(finding(arrow), finding(arrow), newTestAsynxRuntime(t), nil, &mocks.Netbridge{}, nil, testOs(), withoutParent)

			resolved, err := asm.Assemble(t.Context(), arrow.Namespace, domain.MethodInstall, nil, assembler.WithTargetRef(tc.ref))

			require.NoError(t, err)
			assert.Equal(t, tc.want, resolved.Variables[domain.VarRef])
		})
	}
}
