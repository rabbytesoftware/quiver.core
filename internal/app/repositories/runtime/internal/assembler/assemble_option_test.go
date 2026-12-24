package assembler_test

import (
	"context"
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

func recorded(
	arrow *domain.Arrow,
) assembler.GetArrowFn {
	return func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }
}

func TestAssemble_ClaimingNothing_TakesNoPortAndMakesNoFolder(
	t *testing.T,
) {
	root := t.TempDir()
	v, err := vault.New(filepath.Join(root, "vault"), filepath.Join(root, "namespaces"), time.Hour)
	require.NoError(t, err)
	ports := &mocks.Netbridge{AllocatePort: 4000}
	arrow := servingArrow("echo installed")
	asm := assembler.New(recorded(arrow), recorded(arrow), newTestAsynxRuntime(t), v, ports, nil, testOs())

	preview, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil, assembler.ClaimingNothing())

	require.NoError(t, err)
	assert.Zero(t, ports.AllocateCalls)
	assert.NoDirExists(t, preview.WorkDir)

	run, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, ports.AllocateCalls)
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
	asm := assembler.New(recorded(arrow), recorded(arrow), newTestAsynxRuntime(t), nil, nil, nil, testOs())

	preview, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil, assembler.ClaimingNothing())

	require.NoError(t, err)
	assert.Empty(t, preview.WorkDir)
}

func TestAssemble_WithManifest_ReadsItInsteadOfTheRow(
	t *testing.T,
) {
	installed, target := testArrowWithInstall(), servingArrow("echo target")
	target.Resolved = domain.Resolved{Ref: "v2.0.0"}
	base := assembler.New(recorded(installed), recorded(installed), newTestAsynxRuntime(t), nil, nil, nil, testOs())
	asm := assembler.NewPlanned(base, recorded(nil), testOs())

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
	asm := assembler.New(recorded(arrow), recorded(arrow), newTestAsynxRuntime(t), &mocks.Vault{WorkDirErr: vault.ErrWorkDirCollision}, nil, nil, testOs())

	_, err := asm.Assemble(t.Context(), testNs(), domain.MethodInstall, nil, assembler.ClaimingNothing())

	require.ErrorIs(t, err, apperrors.ErrAlreadyExists)
}
