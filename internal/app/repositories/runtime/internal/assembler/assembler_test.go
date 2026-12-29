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
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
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

func TestAssemble_Success(t *testing.T) {
	ns := testNs()
	arrow := testArrowWithInstall()

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	vault := &mocks.Vault{WorkDirValue: "/tmp/workdir"}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, vault, nil, nil, testOs(), nil)
	result, err := asm.Assemble(context.Background(), ns, domain.MethodInstall, nil)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Steps) // install step + dep step
	assert.Equal(t, "/tmp/workdir", result.WorkDir)
}

func TestAssemble_ArrowNotFound(t *testing.T) {
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return nil, asynxModels.ErrNotFound
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, nil, nil, testOs(), nil)
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodInstall, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestAssemble_GetArrowError(t *testing.T) {
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return nil, errors.New("db error")
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, nil, nil, testOs(), nil)
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodInstall, nil)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrNotFound)
}

func TestAssemble_PlatformNotSupported(t *testing.T) {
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

	// Build for darwin but arrow only has linux target
	asm := assembler.New(getArrow, getArrow, axRuntime, nil, nil, nil, domain.OSDarwinARM64, nil)
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodInstall, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrPlatformNotSupported)
}

func TestAssemble_MethodNotFound(t *testing.T) {
	arrow := &domain.Arrow{
		Namespace: testNs(),
		Targets: map[domain.OS]domain.Target{
			testOs(): {
				// No methods at all
			},
		},
	}
	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, nil, nil, testOs(), nil)
	// Execute requires non-empty execute steps
	_, err := asm.Assemble(context.Background(), testNs(), domain.MethodExecute, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestAssemble_NilVault_NoWorkDir(t *testing.T) {
	ns := testNs()
	arrow := testArrowWithInstall()

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, nil, nil, testOs(), nil)
	result, err := asm.Assemble(context.Background(), ns, domain.MethodInstall, nil)
	require.NoError(t, err)
	assert.Empty(t, result.WorkDir)
	assert.NotEmpty(t, result.Steps)
}

// A workdir the vault cannot give is fatal to every method: steps would
// otherwise run in the daemon's own working directory. A workdir another
// identity owns is a conflict (409), never a server error.
func TestAssemble_VaultWorkDirError_IsFatal(t *testing.T) {
	testCases := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "collision with another identity", err: vault.ErrWorkDirCollision, wantErr: apperrors.ErrAlreadyExists},
		{name: "any other failure", err: errors.New("disk gone"), wantErr: nil},
	}

	for _, tc := range testCases {
		for _, method := range []string{domain.MethodInstall, domain.MethodUninstall, domain.MethodExecute} {
			t.Run(tc.name+" "+method, func(t *testing.T) {
				arrow := testArrowWithInstall()
				lifecycle := arrow.Targets[testOs()].Lifecycle
				lifecycle.Uninstall = domainStep.StepList{domainStep.NewRunStep("uninstall", "rm -rf data", false, "", true)}
				lifecycle.Execute = domainStep.StepList{domainStep.NewRunStep("execute", "echo run", false, "", true)}
				arrow.Targets[testOs()] = domain.Target{Lifecycle: lifecycle}
				getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }
				asm := assembler.New(getArrow, getArrow, newTestAsynxRuntime(t), &mocks.Vault{WorkDirErr: tc.err}, nil, nil, testOs(), nil)

				_, err := asm.Assemble(context.Background(), testNs(), method, nil)

				require.ErrorIs(t, err, tc.err)
				if tc.wantErr != nil {
					assert.ErrorIs(t, err, tc.wantErr)
				}
			})
		}
	}
}

func TestAssemble_WithUserVars(t *testing.T) {
	ns := testNs()
	arrow := testArrowWithInstall()

	getArrow := func(ctx context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return arrow, nil
	}
	axRuntime := newTestAsynxRuntime(t)

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, nil, nil, testOs(), nil)
	result, err := asm.Assemble(context.Background(), ns, domain.MethodInstall, map[string]string{"MY_VAR": "hello"})
	require.NoError(t, err)
	assert.Equal(t, "hello", result.Variables["MY_VAR"])
}

func TestAssemble_Uninstall_AvailableInIsNil(t *testing.T) {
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

	asm := assembler.New(getArrow, getArrow, axRuntime, nil, nil, nil, testOs(), nil)
	result, err := asm.Assemble(context.Background(), ns, domain.MethodUninstall, nil)
	require.NoError(t, err)
	assert.Nil(t, result.AvailableIn)
}

func TestAssemble_RefVariable(t *testing.T) {
	testCases := []struct {
		name     string
		ns       domain.Namespace
		resolved domain.Resolved
		userVars map[string]string
		opts     []assembler.AssembleOption
		wantRef  string
	}{
		{
			name:     "channel identity takes the resolved ref",
			ns:       "github.com/user/crowbar@stable",
			resolved: domain.Resolved{Ref: "v1.2.0", Commit: "abc"},
			wantRef:  "v1.2.0",
		},
		{
			name:     "target ref wins during an update",
			ns:       "github.com/user/crowbar@stable",
			resolved: domain.Resolved{Ref: "v1.2.0", Commit: "abc"},
			opts:     []assembler.AssembleOption{assembler.WithTargetRef("v1.3.0")},
			wantRef:  "v1.3.0",
		},
		{
			name:    "row with no resolved state falls back to the identity ref",
			ns:      "github.com/user/crowbar@v1.0.0",
			wantRef: "v1.0.0",
		},
		{
			name:    "empty target ref is no override",
			ns:      "github.com/user/crowbar@v1.0.0",
			opts:    []assembler.AssembleOption{assembler.WithTargetRef("")},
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
			getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
				return arrow, nil
			}

			asm := assembler.New(getArrow, getArrow, newTestAsynxRuntime(t), nil, nil, nil, testOs(), nil)
			result, err := asm.Assemble(context.Background(), tc.ns, domain.MethodInstall, tc.userVars, tc.opts...)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRef, result.Variables[domain.VarRef])
		})
	}
}

type folders map[domain.Namespace]string

type foldersVault struct {
	*mocks.Vault
	folders folders
	broken  map[domain.Namespace]error
}

func (v foldersVault) WorkDir(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	return v.folders[ns], v.broken[ns]
}

func TestAssemble_Extension(
	t *testing.T,
) {
	const parentNs = domain.Namespace("github.com/user/parent@stable")
	step := domainStep.StepList{domainStep.NewRunStep("", "add x", false, "", true)}
	extension := &domain.Arrow{
		Extending: domain.Extending{Extends: &domain.Extends{Arrow: parentNs.BareNamespace(), Type: "theme"}},
		Targets: map[domain.OS]domain.Target{testOs(): {
			Lifecycle: domain.TargetLifecycle{Install: step, Update: step, Execute: step, Stop: step, Uninstall: step},
			Methods:   map[string]domain.Method{"sync": {Steps: step}},
		}},
	}
	rule := domain.StepRule{Run: []string{"add *"}}
	accepting := []domain.ExtensionType{{Key: "theme", Rules: map[string]domain.StepRule{
		"install": rule, "execute": rule, "stop": rule, "uninstall": rule, "methods": rule,
	}}}
	everyRun := []string{domain.MethodInstall, domain.MethodUpdate, domain.MethodExecute, "sync"}
	everyMethod := append([]string{domain.MethodStop, domain.MethodUninstall}, everyRun...)
	broken := errors.New("disk")
	testCases := []struct {
		name       string
		methods    []string
		notPlaced  bool
		placeErr   error
		stateErr   error
		readErr    error
		folderErr  error
		state      domain.ArrowState
		accepts    []domain.ExtensionType
		targetRef  string
		want       error
		wantFolder string
	}{
		{name: "it fits", methods: everyMethod, state: domain.ArrowStateRunning, accepts: accepting, wantFolder: "/parent"},
		{name: "the parent changed its mind", methods: everyRun, state: domain.ArrowStateReady, want: apperrors.ErrExtensionNotAccepted},
		{name: "a release a shell would read", methods: []string{domain.MethodUpdate}, state: domain.ArrowStateReady, accepts: accepting, targetRef: "v1;id", want: apperrors.ErrExtensionNotAccepted},
		{name: "the parent is gone", methods: everyRun, state: domain.ArrowStateAbsent, accepts: accepting, want: apperrors.ErrExtensionParentMissing},
		{name: "it was never placed", methods: everyRun, notPlaced: true, want: apperrors.ErrExtensionParentMissing},
		{name: "it leaves a parent that refuses", methods: []string{domain.MethodStop, domain.MethodUninstall}, state: domain.ArrowStateReady, wantFolder: "/parent"},
		{name: "it leaves a parent that is gone", methods: []string{domain.MethodStop, domain.MethodUninstall}, state: domain.ArrowStateAbsent, wantFolder: "/parent"},
		{name: "it leaves without a parent", methods: []string{domain.MethodStop, domain.MethodUninstall}, notPlaced: true},
		{name: "the state of the parent can't be read", methods: everyRun, stateErr: broken, want: broken},
		{name: "the parent can't be read", methods: everyRun, state: domain.ArrowStateReady, readErr: broken, want: broken},
		{name: "the folder of the parent can't be had", methods: everyMethod, state: domain.ArrowStateReady, accepts: accepting, folderErr: broken, want: broken},
		{name: "the edge can't be read", methods: everyMethod, placeErr: broken, want: broken},
	}
	for _, tc := range testCases {
		for _, method := range tc.methods {
			t.Run(tc.name+"/"+method, func(t *testing.T) {
				getArrow := func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
					if ns == parentNs {
						return &domain.Arrow{Namespace: ns, Extending: domain.Extending{Extensions: tc.accepts}}, tc.readErr
					}
					return extension, nil
				}
				parentOf := func(context.Context, domain.Namespace) (domain.Namespace, bool, error) {
					if tc.notPlaced {
						return "", false, nil
					}
					return parentNs, true, tc.placeErr
				}
				axRuntime := &appMocks.AsynxRuntime{GetFn: func(_ context.Context, id string) (domainRuntime.ArrowRuntime, error) {
					if id == parentNs.String() && tc.stateErr != nil {
						return domainRuntime.ArrowRuntime{}, tc.stateErr
					}
					if id == parentNs.String() && tc.state != domain.ArrowStateAbsent {
						return domainRuntime.ArrowRuntime{State: tc.state}, nil
					}
					return domainRuntime.ArrowRuntime{}, asynxModels.ErrNotFound
				}}
				vault := folders{parentNs: "/parent"}
				asm := assembler.New(getArrow, getArrow, axRuntime, foldersVault{Vault: &mocks.Vault{}, folders: vault, broken: map[domain.Namespace]error{parentNs: tc.folderErr}}, nil, nil, testOs(), parentOf)

				resolved, err := asm.Assemble(context.Background(), testNs(), method, nil, assembler.WithTargetRef(tc.targetRef))

				require.ErrorIs(t, err, tc.want)
				assert.Equal(t, tc.wantFolder, resolved.Variables[domain.VarParentPath])
			})
		}
	}
}

func TestAssemble_WithRefusal(
	t *testing.T,
) {
	arrow := testArrowWithInstall()
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }
	refuseWhatIsAbsent := func(current *domainRuntime.ArrowRuntime, _ []domain.ArrowState, _ []domainStep.Step) error {
		if current == nil {
			return asynxModels.ErrValidation
		}
		return nil
	}
	testCases := []struct {
		name    string
		readErr error
		want    error
	}{
		{name: "a row that allows it"},
		{name: "no row", readErr: asynxModels.ErrNotFound, want: asynxModels.ErrValidation},
		{name: "a row that can't be read is judged when the run is saved", readErr: assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := &appMocks.AsynxRuntime{GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
				return domainRuntime.ArrowRuntime{Ref: testNs()}, tc.readErr
			}}
			asm := assembler.New(getArrow, getArrow, rows, nil, nil, nil, testOs(), nil)

			_, err := asm.Assemble(context.Background(), testNs(), domain.MethodInstall, nil, assembler.WithRefusal(refuseWhatIsAbsent))

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestAssemble_ExtensionAsksForItsOwnPortOnce(
	t *testing.T,
) {
	const parentNs = domain.Namespace("github.com/user/parent@stable")
	run := func(command string) domainStep.StepList {
		return domainStep.StepList{domainStep.NewRunStep("", command, false, "", true)}
	}
	extension := &domain.Arrow{
		Extending: domain.Extending{Extends: &domain.Extends{Arrow: parentNs.BareNamespace(), Type: "theme"}},
		Netbridge: []netbridge.PortDef{{Name: "PORT", Protocol: netbridge.ProtocolTCP}},
		Targets: map[domain.OS]domain.Target{testOs(): {
			Lifecycle: domain.TargetLifecycle{Install: run("add x"), Uninstall: run("add ${PORT}")},
			Methods:   map[string]domain.Method{"serve": {Steps: append(run("add ${PORT}"), run("add ${PORT}")...)}},
		}},
	}
	rule := domain.StepRule{Run: []string{"add *"}}
	accepting := []domain.ExtensionType{{
		Key: "theme", Allow: []string{"ports"}, Rules: map[string]domain.StepRule{"install": rule, "methods": rule, "uninstall": rule},
	}}
	testCases := []struct {
		name    string
		method  string
		accepts []domain.ExtensionType
		parent  domain.ArrowState
		held    string
		asked   int
		want    error
	}{
		{name: "a method that names it twice", method: "serve", accepts: accepting, parent: domain.ArrowStateRunning, asked: 1},
		{name: "a method that names it and has it", method: "serve", accepts: accepting, parent: domain.ArrowStateRunning, held: "4100"},
		{name: "a method that doesn't name it", method: domain.MethodInstall, accepts: accepting, parent: domain.ArrowStateRunning},
		{name: "one its parent refuses", method: "serve", parent: domain.ArrowStateRunning, want: apperrors.ErrExtensionNotAccepted},
		{name: "one without its parent", method: "serve", accepts: accepting, parent: domain.ArrowStateAbsent, want: apperrors.ErrExtensionParentMissing},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			getArrow := func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
				if ns == parentNs {
					return &domain.Arrow{Namespace: ns, Extending: domain.Extending{Extensions: tc.accepts}}, nil
				}
				return extension, nil
			}
			parentOf := func(context.Context, domain.Namespace) (domain.Namespace, bool, error) { return parentNs, true, nil }
			rows := &appMocks.AsynxRuntime{GetFn: func(_ context.Context, id string) (domainRuntime.ArrowRuntime, error) {
				if id == parentNs.String() {
					return domainRuntime.ArrowRuntime{State: tc.parent}, nil
				}
				return domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{Variables: map[string]string{"PORT": tc.held}}}, nil
			}}
			ports := &mocks.Netbridge{AllocatePort: 4200}
			asm := assembler.New(getArrow, getArrow, rows, &mocks.Vault{WorkDirValue: "/parent"}, ports, nil, testOs(), parentOf)

			_, err := asm.Assemble(context.Background(), testNs(), tc.method, nil)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.asked, ports.AllocateCalls)
		})
	}
}
