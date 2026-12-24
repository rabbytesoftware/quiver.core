package assembler_test

import (
	"context"
	"errors"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

func testOs() domain.OS {
	return domain.OSDarwinARM64
}

func newTestAsynxRuntime(t *testing.T) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func testArrowWithInstall() *domain.Arrow {
	return &domain.Arrow{
		Namespace: testNs(),
		ArrowMeta: domain.ArrowMeta{Name: "test arrow"},
		Targets: map[domain.OS]domain.Target{
			testOs(): {
				Lifecycle: domain.TargetLifecycle{
					Install: domainStep.StepList{
						domainStep.NewRunStep("install", "echo install", false, "", true),
					},
				},
			},
		},
	}
}

func TestAssemble_Success(
	t *testing.T,
) {
	ns := testNs()
	arrow := testArrowWithInstall()

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	vault := &mocks.Vault{WorkDirValue: "/tmp/workdir"}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, vault, &mocks.Netbridge{}, nil, testOs())
	result, err := asm.Assemble(context.Background(), ns, domain.MethodInstall, nil)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Steps)
	assert.Equal(t, "/tmp/workdir", result.WorkDir)
}

func TestAssemble_ArrowNotFound(
	t *testing.T,
) {
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return nil, asynxModels.ErrNotFound
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, testOs())
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodInstall, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestAssemble_GetArrowError(
	t *testing.T,
) {
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return nil, errors.New("db error")
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, testOs())
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodInstall, nil)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrNotFound)
}

func TestAssemble_PlatformNotSupported(
	t *testing.T,
) {
	arrow := &domain.Arrow{
		Namespace: testNs(),
		Targets: map[domain.OS]domain.Target{
			domain.OSLinuxAMD64: {
				Lifecycle: domain.TargetLifecycle{
					Install: domainStep.StepList{
						domainStep.NewRunStep("install", "echo hi", false, "", true),
					},
				},
			},
		},
	}
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, domain.OSDarwinARM64)
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodInstall, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrPlatformNotSupported)
}

func TestAssemble_MethodNotFound(
	t *testing.T,
) {
	arrow := &domain.Arrow{
		Namespace: testNs(),
		Targets: map[domain.OS]domain.Target{
			testOs(): {},
		},
	}
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, testOs())
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodExecute, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestAssemble_NilVault_NoWorkDir(
	t *testing.T,
) {
	ns := testNs()
	arrow := testArrowWithInstall()

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, testOs())
	result, err := asm.Assemble(context.Background(), ns, domain.MethodInstall, nil)
	require.NoError(t, err)
	assert.Empty(t, result.WorkDir)
	assert.NotEmpty(t, result.Steps)
}

var errDiskGone = errors.New("disk gone")

func TestAssemble_VaultWorkDirError_IsFatal(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "collision with another identity", err: vault.ErrWorkDirCollision, wantErr: apperrors.ErrAlreadyExists},
		{name: "any other failure", err: errDiskGone, wantErr: errDiskGone},
	}

	for _, tc := range testCases {
		for _, method := range []string{domain.MethodInstall, domain.MethodUninstall, domain.MethodExecute} {
			t.Run(tc.name+" "+method, refusesWithoutWorkDir(method, tc.err, tc.wantErr))
		}
	}
}

func finding(
	arrow *domain.Arrow,
) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
	return func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }
}

func refusesWithoutWorkDir(
	method string,
	cause error,
	want error,
) func(t *testing.T) {
	return func(t *testing.T) {
		arrow := testArrowWithInstall()
		lifecycle := arrow.Targets[testOs()].Lifecycle
		lifecycle.Uninstall = domainStep.StepList{domainStep.NewRunStep("uninstall", "rm -rf data", false, "", true)}
		lifecycle.Execute = domainStep.StepList{domainStep.NewRunStep("execute", "echo run", false, "", true)}
		arrow.Targets[testOs()] = domain.Target{Lifecycle: lifecycle}
		asm := assembler.New(finding(arrow), finding(arrow), newTestAsynxRuntime(t), &mocks.Vault{WorkDirErr: cause}, &mocks.Netbridge{}, nil, testOs())

		_, err := asm.Assemble(context.Background(), testNs(), method, nil)

		require.ErrorIs(t, err, cause)
		require.ErrorIs(t, err, want)
	}
}

func TestAssemble_WithUserVars(
	t *testing.T,
) {
	ns := testNs()
	arrow := testArrowWithInstall()

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, testOs())
	result, err := asm.Assemble(context.Background(), ns, domain.MethodInstall, map[string]string{"MY_VAR": "hello"})
	require.NoError(t, err)
	assert.Equal(t, "hello", result.Variables["MY_VAR"])
}

func TestAssemble_Uninstall_AvailableInIsNil(
	t *testing.T,
) {
	ns := testNs()
	arrow := &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			testOs(): {
				Lifecycle: domain.TargetLifecycle{
					Uninstall: domainStep.StepList{
						domainStep.NewRunStep("uninstall", "echo uninstall", false, "", true),
					},
				},
			},
		},
	}
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, &mocks.Netbridge{}, nil, testOs())
	result, err := asm.Assemble(context.Background(), ns, domain.MethodUninstall, nil)
	require.NoError(t, err)
	assert.Nil(t, result.AvailableIn)
}

func TestAssemble_RefVariable(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		ns       domain.Namespace
		resolved domain.Resolved
		userVars map[string]string
		wantRef  string
	}{
		{
			name:     "channel identity takes the resolved ref",
			ns:       "github.com/user/crowbar@stable",
			resolved: domain.Resolved{Ref: "v1.2.0", Commit: "abc"},
			wantRef:  "v1.2.0",
		},
		{
			name:    "row with no resolved state falls back to the identity ref",
			ns:      "github.com/user/crowbar@v1.0.0",
			wantRef: "v1.0.0",
		},
		{
			name:     "user supplied REF stays reserved",
			ns:       "github.com/user/crowbar@stable",
			resolved: domain.Resolved{Ref: "v1.2.0"},
			userVars: map[string]string{domain.VarRef: "evil"},
			wantRef:  "v1.2.0",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := testArrowWithInstall()
			arrow.Namespace = tc.ns
			arrow.Resolved = tc.resolved
			asm := assembler.New(finding(arrow), finding(arrow), newTestAsynxRuntime(t), nil, &mocks.Netbridge{}, nil, testOs())
			result, err := asm.Assemble(context.Background(), tc.ns, domain.MethodInstall, tc.userVars)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRef, result.Variables[domain.VarRef])
		})
	}
}

func TestAssemble_WithRecorded_UsesWhatTheRunRecorded(
	t *testing.T,
) {
	arrow := testArrowWithInstall()
	arrow.Variables = []domain.Variable{{Name: "TOKEN"}}
	stop := domainStep.NewRunStep("stop", "./stop ${TOKEN}", false, "", true)
	arrow.Targets[testOs()] = domain.Target{Lifecycle: domain.TargetLifecycle{Stop: domainStep.StepList{stop}}}
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }
	folders := &mocks.Vault{WorkDirErr: vault.ErrFoldersUnreadable}
	asm := assembler.New(getArrow, getArrow, newTestAsynxRuntime(t), folders, nil, nil, testOs())
	run := domainRuntime.Execution{WorkDir: "/srv/game", Variables: map[string]string{"TOKEN": "x"}}

	got, err := asm.Assemble(context.Background(), testNs(), domain.MethodStop, nil, assembler.WithRecorded(run))
	require.NoError(t, err)
	_, missing := asm.Assemble(
		context.Background(),
		testNs(),
		domain.MethodStop,
		nil,
		assembler.WithRecorded(domainRuntime.Execution{WorkDir: "/srv/game"}),
	)

	assert.Equal(t, []domainStep.Step{stop}, got.Steps)
	assert.Equal(t, run.Variables, got.Variables)
	assert.Equal(t, run.WorkDir, got.WorkDir)
	assert.Empty(t, folders.WorkDirNamespaces)
	assert.ErrorIs(t, missing, apperrors.ErrMissingVariable)
}

func TestAssemble_ClaimingNothing_OfTheArrowItIsGiven(
	t *testing.T,
) {
	unread := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, errors.New("read the row") }
	elsewhere := testArrowWithInstall()
	elsewhere.Targets = map[domain.OS]domain.Target{domain.OSWindowsAMD64: {}}
	testCases := []struct {
		name string
		next *domain.Arrow
		user map[string]string
		want error
	}{
		{name: "everything can be had", next: nextRelease(), user: map[string]string{"GAME_PORT": "25566", "TOKEN": "x"}},
		{name: "a number that can't be had", next: nextRelease(), user: map[string]string{"GAME_PORT": "25565", "TOKEN": "x"}, want: apperrors.ErrPortTaken},
		{name: "a value its install steps need", next: nextRelease(), want: apperrors.ErrMissingVariable},
		{name: "another platform", next: elsewhere, want: apperrors.ErrPlatformNotSupported},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nb := &mocks.Netbridge{Taken: []int{25565}}
			asm := assembler.New(unread, unread, newTestAsynxRuntime(t), nil, nb, nil, testOs())

			_, err := asm.Assemble(t.Context(), testNs(), domain.MethodUpdate, tc.user, assembler.WithManifest(tc.next), assembler.ClaimingNothing())

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, nb.Requests(), "nothing is reserved")
		})
	}
}

func nextRelease() *domain.Arrow {
	next := testArrowWithInstall()
	next.Variables = []domain.Variable{{Name: "TOKEN"}}
	next.Netbridge = []netbridge.PortDef{{Name: "GAME_PORT", Protocol: netbridge.ProtocolTCP}}
	next.Targets[testOs()] = domain.Target{Lifecycle: domain.TargetLifecycle{
		Install: domainStep.StepList{domainStep.NewRunStep("install", "./install ${TOKEN}", false, "", true)},
	}}
	return next
}
