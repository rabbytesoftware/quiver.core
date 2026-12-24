package launch_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func newTestAsynxRuntime(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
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

func successAssembler() *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(_ context.Context, _ domain.Namespace, _ string, _ map[string]string) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{
				Steps: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
			}, nil
		},
	}
}

func errorAssembler(
	err error,
) *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(
			_ context.Context,
			_ domain.Namespace,
			_ string,
			_ map[string]string,
		) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{}, err
		},
	}
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

func installOrder(
	ns domain.Namespace,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodInstall}
}

func updateOrder(
	ns domain.Namespace,
	targetRef string,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodUpdate, TargetRef: targetRef}
}

func seedRunningRuntime(
	t *testing.T,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := axRuntime.Send(context.Background(), setRuntimeStateCmd{
		ns:    ns,
		state: domain.ArrowStateRunning,
		exec: &domainRuntime.Execution{
			Method: domain.MethodExecute,
		},
	})
	require.NoError(t, err)
}

func seedRun(
	t *testing.T,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	run domainRuntime.Execution,
) {
	t.Helper()
	_, err := axRuntime.Send(context.Background(), setRuntimeStateCmd{
		ns:    testNs(),
		state: domain.ArrowStateRunning,
		exec:  &run,
	})
	require.NoError(t, err)
}

type setRuntimeStateCmd struct {
	ns      domain.Namespace
	state   domain.ArrowState
	exec    *domainRuntime.Execution
	process *domainRuntime.Process
}

func (c setRuntimeStateCmd) AggregateID() string { return c.ns.String() }

func (c setRuntimeStateCmd) EventName() string { return "runtime.seeded." + c.ns.String() }

func (c setRuntimeStateCmd) ShouldSnapshot() bool { return true }

func (c setRuntimeStateCmd) Validate(
	_ *domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c setRuntimeStateCmd) EmitEvent(
	_ *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:       c.ns,
		State:     c.state,
		Execution: c.exec,
		Process:   c.process,
	}
}

func seedReadyRuntime(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), setRuntimeStateCmd{ns: ns, state: domain.ArrowStateReady})
	require.NoError(t, err)
}

func TestBeginInstall_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginInstall(context.Background(), installOrder(ns))
	require.NoError(t, err)
}

func TestBeginInstall_AssemblerError(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)

	repo := launch.New(axRuntime, errorAssembler(apperrors.ErrNotFound), absent)

	err := repo.BeginInstall(context.Background(), installOrder(testNs()))
	require.Error(t, err)
}

func TestBeginInstall_StateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginInstall(context.Background(), installOrder(ns))
	require.NoError(t, err)

	err = repo.BeginInstall(context.Background(), installOrder(ns))
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginUninstall_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	asm := &runtimeMocks.MockAssembler{
		AssembleFn: func(
			_ context.Context,
			_ domain.Namespace,
			_ string,
			_ map[string]string,
		) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{
				Steps: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
			}, nil
		},
	}

	repo := launch.New(axRuntime, asm, absent)

	_, err := axRuntime.Send(context.Background(), setRuntimeStateCmd{
		ns:    ns,
		state: domain.ArrowStateReady,
	})
	require.NoError(t, err)

	err = repo.BeginUninstall(context.Background(), ns, nil)
	require.NoError(t, err)
}

func TestBeginStop_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	seedRunningRuntime(t, axRuntime, ns)

	err := repo.BeginStop(context.Background(), ns)
	require.NoError(t, err)
}

func TestBeginStop_NotRunning_StateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginStop_StateViolation_ReturnsErrStateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginInstall_SendError_Generic(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)

	repo := launch.New(axRuntime, successAssembler(), absent)

	_ = axRuntime.Shutdown(context.Background())

	err := repo.BeginInstall(context.Background(), installOrder(testNs()))
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginStop_SendError_Generic(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	repo := launch.New(axRuntime, successAssembler(), absent)

	seedRunningRuntime(t, axRuntime, ns)
	_ = axRuntime.Shutdown(context.Background())

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

func arrowWithStop(
	steps ...domainStep.Step,
) *domain.Arrow {
	return &domain.Arrow{
		Namespace: testNs(),
		Targets:   map[domain.OS]domain.Target{domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{Stop: steps}}},
	}
}

func assemblerWithoutFolder(
	t *testing.T,
	arrow *domain.Arrow,
) assembler.Assembler {
	t.Helper()
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil }
	return assembler.New(
		getArrow,
		getArrow,
		newTestAsynxRuntime(t),
		&mocks.Vault{WorkDirErr: vault.ErrFoldersUnreadable},
		nil,
		nil,
		domain.OSLinuxAMD64,
	)
}

func TestBeginStop_FolderThatCannotBeUsed(
	t *testing.T,
) {
	step := domainStep.NewRunStep("save the world", "./stop ${PORT}", false, "", true)
	recorded := map[string]string{"PORT": "25565"}
	quit := []domainRuntime.StepProgress{{
		Step:   domainStep.NewSignalStep("Quit", domainStep.SignalKindGraceful, "", true),
		Status: domainRuntime.StepStatusPending,
	}}
	tests := []struct {
		name  string
		arrow *domain.Arrow
		run   domainRuntime.Execution
		want  domainRuntime.Execution
	}{
		{
			name:  "stops in the folder the run began in",
			arrow: arrowWithStop(step),
			run:   domainRuntime.Execution{Method: domain.MethodExecute, WorkDir: "/srv/game", Variables: recorded},
			want: domainRuntime.Execution{
				Method:    domain.MethodStop,
				WorkDir:   "/srv/game",
				Variables: recorded,
				Steps:     []domainRuntime.StepProgress{{Status: domainRuntime.StepStatusPending, Step: step}},
			},
		},
		{
			name:  "nothing recorded, so its steps are skipped",
			arrow: arrowWithStop(step),
			run:   domainRuntime.Execution{Method: domain.MethodExecute, Variables: recorded},
			want: domainRuntime.Execution{
				Method:       domain.MethodStop,
				Variables:    recorded,
				Steps:        quit,
				StepsSkipped: true,
			},
		},
		{
			name:  "it has no stop steps to skip",
			arrow: arrowWithStop(),
			run:   domainRuntime.Execution{Method: domain.MethodExecute, WorkDir: "/srv/game", Variables: recorded},
			want: domainRuntime.Execution{
				Method:    domain.MethodStop,
				Variables: recorded,
				Steps:     quit,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			axRuntime := newTestAsynxRuntime(t)
			seedRun(t, axRuntime, tt.run)

			err := launch.New(axRuntime, assemblerWithoutFolder(t, tt.arrow), absent).BeginStop(context.Background(), testNs())

			require.NoError(t, err)
			got, err := axRuntime.Get(context.Background(), testNs().String())
			require.NoError(t, err)
			tt.want.ID, tt.want.Stops = got.Execution.ID, &tt.run
			assert.Equal(t, &tt.want, got.Execution)
		})
	}
}

func TestBeginStop_AssemblerGenericError_ReturnsError(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()

	errAsm := &runtimeMocks.MockAssembler{
		AssembleFn: func(
			_ context.Context,
			_ domain.Namespace,
			_ string,
			_ map[string]string,
		) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{}, errors.New("assembler internal error")
		},
	}

	repo := launch.New(axRuntime, errAsm, absent)

	seedRunningRuntime(t, axRuntime, ns)

	err := repo.BeginStop(context.Background(), ns)
	require.Error(t, err)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginExecution_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	repo := launch.New(axRuntime, successAssembler(), absent)
	seedReadyRuntime(t, axRuntime, ns)

	require.NoError(t, repo.BeginExecution(context.Background(), ns, domain.MethodExecute, nil))

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.NotEmpty(t, got.Execution.ID, "every execution must be identifiable")
}

func TestBeginExecution_AssemblerError(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	repo := launch.New(axRuntime, errorAssembler(apperrors.ErrMethodNotFound), absent)

	err := repo.BeginExecution(context.Background(), testNs(), "custom", nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestBeginExecution_NotReady_StateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginExecution_SendError_Generic(
	t *testing.T,
) {
	sendErr := errors.New("send failed")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(
			_ context.Context,
			_ asynxModels.Command[domainRuntime.ArrowRuntime],
		) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := launch.New(ax, successAssembler(), absent)

	err := repo.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, sendErr)
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginUninstall_AssemblerError(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	repo := launch.New(axRuntime, errorAssembler(apperrors.ErrMethodNotFound), absent)

	err := repo.BeginUninstall(context.Background(), testNs(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestBeginUninstall_NotReady_StateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginUninstall(context.Background(), testNs(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginUninstall_SendError_Generic(
	t *testing.T,
) {
	sendErr := errors.New("send failed")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(
			_ context.Context,
			_ asynxModels.Command[domainRuntime.ArrowRuntime],
		) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := launch.New(ax, successAssembler(), absent)

	err := repo.BeginUninstall(context.Background(), testNs(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, sendErr)
}

func TestBeginUpdate_Success(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	repo := launch.New(axRuntime, successAssembler(), absent)
	seedReadyRuntime(t, axRuntime, ns)

	require.NoError(t, repo.BeginUpdate(context.Background(), updateOrder(ns, "")))

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateUpdating, got.State)
	assert.NotEmpty(t, got.Execution.ID, "every execution must be identifiable")
}

func TestBeginUpdate_StoresResolvedVariables(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	ns := testNs()
	asm := &runtimeMocks.MockAssembler{
		AssembleFn: func(
			_ context.Context,
			_ domain.Namespace,
			_ string,
			_ map[string]string,
		) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{
				Steps: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)},
				Variables: map[string]string{
					"WORKDIR":                  "/resolved/workdir",
					"QUIVER_RELEASE_ASSET_URL": "http://example.invalid/asset",
				},
			}, nil
		},
	}
	repo := launch.New(axRuntime, asm, absent)
	seedReadyRuntime(t, axRuntime, ns)

	order := updateOrder(ns, "")
	order.Variables = map[string]string{"QUIVER_RELEASE_ASSET_URL": "http://example.invalid/asset"}
	require.NoError(t, repo.BeginUpdate(context.Background(), order))

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	require.NotNil(t, got.Execution)
	assert.Equal(t, "/resolved/workdir", got.Execution.Variables["WORKDIR"],
		"Execution.Variables must be the assembler's resolved map, not the caller's raw input — the wizard run request reads Variables straight off this field")
}

func TestBeginUpdate_AssemblerError(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	repo := launch.New(axRuntime, errorAssembler(apperrors.ErrMethodNotFound), absent)

	err := repo.BeginUpdate(context.Background(), updateOrder(testNs(), ""))
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrMethodNotFound)
}

func TestBeginUpdate_Absent_StateViolation(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	repo := launch.New(axRuntime, successAssembler(), absent)

	err := repo.BeginUpdate(context.Background(), updateOrder(testNs(), ""))
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestBeginUpdate_SendError_Generic(
	t *testing.T,
) {
	sendErr := errors.New("send failed")
	ax := &appMocks.AsynxRuntime{
		SendFn: func(
			_ context.Context,
			_ asynxModels.Command[domainRuntime.ArrowRuntime],
		) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, sendErr
		},
	}
	repo := launch.New(ax, successAssembler(), absent)

	err := repo.BeginUpdate(context.Background(), updateOrder(testNs(), ""))
	require.Error(t, err)
	assert.ErrorIs(t, err, sendErr)
}

func TestBeginStop_PipelineFailedEveryTime_StateViolation(
	t *testing.T,
) {
	ax := &appMocks.AsynxRuntime{
		SendFn: func(
			_ context.Context,
			_ asynxModels.Command[domainRuntime.ArrowRuntime],
		) (asynxModels.Event[domainRuntime.ArrowRuntime], error) {
			return asynxModels.Event[domainRuntime.ArrowRuntime]{}, asynxModels.ErrPipelineFailed
		},
	}
	repo := launch.New(ax, successAssembler(), absent)

	err := repo.BeginStop(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func updatableArrow(
	ns domain.Namespace,
	available *domain.Available,
) *domain.Arrow {
	return &domain.Arrow{
		Namespace: ns,
		Resolved:  domain.Resolved{Ref: "v1.2.0", Commit: "old"},
		Available: available,
		Targets: map[domain.OS]domain.Target{
			domain.OSDarwinARM64: {
				Lifecycle: domain.TargetLifecycle{
					Update: domainStep.StepList{
						domainStep.NewRunStep("update", "echo ${REF}", false, "", true),
					},
				},
			},
		},
	}
}

func TestBeginUpdate_RefVariable(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		available *domain.Available
		target    string
		wantRef   string
	}{
		{name: "target ref", available: &domain.Available{Ref: "v1.3.0", Commit: "new"}, target: "v1.3.0", wantRef: "v1.3.0"},
		{name: "a newer available does not replace the target", available: &domain.Available{Ref: "v1.4.0", Commit: "newer"}, target: "v1.3.0", wantRef: "v1.3.0"},
		{name: "no target falls back to resolved", available: &domain.Available{Ref: "v1.4.0", Commit: "newer"}, target: "", wantRef: "v1.2.0"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			ns := domain.Namespace("github.com/user/crowbar@stable")
			getArrow := alwaysArrow(updatableArrow(ns, tc.available))
			repo := launch.New(ax, assembler.New(getArrow, getArrow, ax, nil, nil, nil, domain.OSDarwinARM64), absent)
			seedReadyRuntime(t, ax, ns)

			require.NoError(t, repo.BeginUpdate(context.Background(), updateOrder(ns, tc.target)))

			got, err := ax.Get(context.Background(), ns.String())
			require.NoError(t, err)
			require.NotNil(t, got.Execution)
			assert.Equal(t, tc.wantRef, got.Execution.Variables[domain.VarRef])
		})
	}
}

func alwaysArrow(
	arrow *domain.Arrow,
) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, error) {
		return arrow, nil
	}
}

func TestBeginUpdate_CatalogReadFails_ReturnsError(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	ns := domain.Namespace("github.com/user/crowbar@stable")
	getArrow := func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, error) {
		return nil, assert.AnError
	}
	repo := launch.New(ax, assembler.New(getArrow, getArrow, ax, nil, nil, nil, domain.OSDarwinARM64), absent)
	seedReadyRuntime(t, ax, ns)

	require.ErrorIs(t, repo.BeginUpdate(context.Background(), updateOrder(ns, "v1.3.0")), assert.AnError)
}

func absent(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return nil, nil
}

func TestReassemble_KeepsTheAnswersAndDropsWhatQuiverComputed(
	t *testing.T,
) {
	var got map[string]string
	asm := &runtimeMocks.MockAssembler{
		AssembleFn: func(
			_ context.Context,
			_ domain.Namespace,
			_ string,
			vars map[string]string,
		) (assembler.ResolvedExecution, error) {
			got = vars
			return assembler.ResolvedExecution{Steps: domainStep.StepList{domainStep.NewRunStep("s", "echo hi", false, "", true)}}, nil
		},
	}
	repo := launch.New(newTestAsynxRuntime(t), asm, absent)

	steps, err := repo.Reassemble(context.Background(), testNs(), domain.MethodUpdate, map[string]string{
		"PORT":        "8080",
		domain.VarRef: "v1.3.0",
		"github.com/user/dep@v1" + domain.NamespaceSeparator + "WORKDIR": "/dep",
	})

	require.NoError(t, err)
	assert.Len(t, steps, 1)
	assert.Equal(t, map[string]string{"PORT": "8080"}, got)
}

func TestReassemble_AssemblerError_NamesTheMethod(
	t *testing.T,
) {
	repo := launch.New(newTestAsynxRuntime(t), errorAssembler(apperrors.ErrNotFound), absent)

	_, err := repo.Reassemble(context.Background(), testNs(), domain.MethodInstall, nil)

	require.ErrorIs(t, err, apperrors.ErrNotFound)
	assert.ErrorContains(t, err, domain.MethodInstall)
}

func TestStateViolation_NamesTheOperationAndTheCurrentState(
	t *testing.T,
) {
	running := func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning}, nil
	}
	for method, operation := range map[string]string{domain.MethodExecute: "run", "backup": "backup"} {
		t.Run(method, func(
			t *testing.T,
		) {
			repo := launch.New(newTestAsynxRuntime(t), successAssembler(), running)

			err := repo.BeginExecution(context.Background(), testNs(), method, nil)

			assert.Equal(t, apperrors.NewStateViolation(operation, string(domain.ArrowStateRunning)), err)
		})
	}
}

func TestPrepare_ByTheStateOfTheArrow(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		order   domainRuntime.RunOrder
		state   domain.ArrowState
		wantErr error
	}{
		{"install an absent arrow", installOrder(testNs()), domain.ArrowStateAbsent, nil},
		{"install a removed arrow", installOrder(testNs()), domain.ArrowStateRemoved, nil},
		{"install an installed arrow", installOrder(testNs()), domain.ArrowStateReady, apperrors.NewStateViolation("install", "ready")},
		{"update an outdated arrow", updateOrder(testNs(), "v2"), domain.ArrowStateOutdated, nil},
		{"update an arrow that is up to date", updateOrder(testNs(), "v2"), domain.ArrowStateReady, nil},
		{"update a running arrow", updateOrder(testNs(), "v2"), domain.ArrowStateRunning, nil},
		{"update an absent arrow", updateOrder(testNs(), "v2"), domain.ArrowStateAbsent, apperrors.NewStateViolation("update", "absent")},
		{"update an arrow that updates", updateOrder(testNs(), "v2"), domain.ArrowStateUpdating, apperrors.NewStateViolation("update", "updating")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := newTestAsynxRuntime(t)

			err := launch.New(ax, successAssembler(), always(tc.state)).Prepare(t.Context(), tc.order)

			assert.Equal(t, tc.wantErr, err)
			exists, existsErr := ax.Exists(t.Context(), testNs().String())
			require.NoError(t, existsErr)
			assert.False(t, exists, "preparing begins nothing")
		})
	}
}

func always(
	state domain.ArrowState,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{State: state}, nil
	}
}

func TestPrepare_Fails(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)

	err := launch.New(ax, errorAssembler(apperrors.ErrMissingVariable), absent).Prepare(t.Context(), installOrder(testNs()))
	require.ErrorIs(t, err, apperrors.ErrMissingVariable)

	unknown := func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return nil, assert.AnError
	}
	err = launch.New(ax, successAssembler(), unknown).Prepare(t.Context(), installOrder(testNs()))
	require.ErrorIs(t, err, assert.AnError)
}

func TestPrepare_AMethodRunsBeside_NamesIt(
	t *testing.T,
) {
	beside := func(
		context.Context,
		domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		return &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady, SideRun: &domainRuntime.Execution{Method: "backup"}}, nil
	}

	err := launch.New(newTestAsynxRuntime(t), successAssembler(), beside).Prepare(t.Context(), updateOrder(testNs(), "v2"))

	assert.Equal(t, apperrors.NewMethodRunning("backup"), err)
}

func TestBegin_KeepsTheJobAndItsHoldingFolder(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		begin func(repo launch.Launch, order domainRuntime.RunOrder) error
		order domainRuntime.RunOrder
		seed  func(t *testing.T, ax asynx.Asynx[domainRuntime.ArrowRuntime], ns domain.Namespace)
	}{
		{
			"install",
			func(repo launch.Launch, order domainRuntime.RunOrder) error {
				return repo.BeginInstall(t.Context(), order)
			},
			installOrder(testNs()),
			func(*testing.T, asynx.Asynx[domainRuntime.ArrowRuntime], domain.Namespace) {},
		},
		{
			"update",
			func(repo launch.Launch, order domainRuntime.RunOrder) error {
				return repo.BeginUpdate(t.Context(), order)
			},
			updateOrder(testNs(), "v2"),
			seedReadyRuntime,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := newTestAsynxRuntime(t)
			tc.seed(t, ax, testNs())
			order := tc.order
			order.JobID, order.Holding = "job-1", "/held"

			require.NoError(t, tc.begin(launch.New(ax, successAssembler(), absent), order))

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, "job-1", got.Execution.JobID)
			assert.Equal(t, "/held", got.Execution.Holding)
		})
	}
}

func reads(
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error) {
		rt, err := ax.Get(ctx, ns.String())
		return &rt, err
	}
}

func assembles(
	resolved assembler.ResolvedExecution,
) *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{AssembleFn: func(
		context.Context,
		domain.Namespace,
		string,
		map[string]string,
	) (assembler.ResolvedExecution, error) {
		return resolved, nil
	}}
}

type stateCase struct {
	state     domain.ArrowState
	available []domain.ArrowState
	main      bool
	beside    bool
}

func (c stateCase) refused() error {
	if c.main || c.beside {
		return nil
	}
	return apperrors.NewStateViolation("backup", string(c.state))
}

func everyStateAgainst(
	available []domain.ArrowState,
	main []domain.ArrowState,
	beside bool,
) (cases []stateCase) {
	states := []domain.ArrowState{
		domain.ArrowStateAbsent, domain.ArrowStateInstalling, domain.ArrowStateUpdating, domain.ArrowStateReady,
		domain.ArrowStateRunning, domain.ArrowStateStopping, domain.ArrowStateDraining, domain.ArrowStateDetached,
		domain.ArrowStateUninstalling, domain.ArrowStateRemoved, domain.ArrowStateOutdated,
	}
	for _, state := range states {
		cases = append(cases, stateCase{
			state:     state,
			available: available,
			main:      slices.Contains(main, state),
			beside:    beside && state == domain.ArrowStateRunning,
		})
	}
	return cases
}

func TestBeginExecution_EveryStateAgainstEveryMethod(
	t *testing.T,
) {
	resting := []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateOutdated}
	running := []domain.ArrowState{domain.ArrowStateRunning}
	either := []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateRunning}
	tests := slices.Concat(
		everyStateAgainst(nil, resting, false),
		everyStateAgainst(running, nil, true),
		everyStateAgainst(either, resting, true),
	)

	for _, tc := range tests {
		t.Run(fmt.Sprint(tc.available, " while ", tc.state), func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.Send(t.Context(), setRuntimeStateCmd{ns: testNs(), state: tc.state})
			require.NoError(t, err)
			repo := launch.New(ax, assembles(assembler.ResolvedExecution{AvailableIn: tc.available}), reads(ax))

			began := repo.BeginExecution(t.Context(), testNs(), "backup", nil)

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.beside, got.SideRun != nil)
			assert.Equal(t, tc.main, got.Execution != nil)
			assert.Equal(t, tc.refused(), began)
		})
	}
}

func TestBeginExecution_SecondMethodBeside_NamesTheFirst(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	seedRunningRuntime(t, ax, testNs())
	resolved := assembler.ResolvedExecution{AvailableIn: []domain.ArrowState{domain.ArrowStateRunning}}
	repo := launch.New(ax, assembles(resolved), reads(ax))
	require.NoError(t, repo.BeginExecution(t.Context(), testNs(), "backup", nil))

	err := repo.BeginExecution(t.Context(), testNs(), "check", nil)

	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "method_running", code)
	assert.Equal(t, map[string]any{"method": "backup"}, detail)
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, "backup", got.SideRun.Method)
}

func TestBeginStop_WithoutSteps_AsksTheProgramToQuit(
	t *testing.T,
) {
	quit := []domainRuntime.StepProgress{{
		Step:   domainStep.NewSignalStep("Quit", domainStep.SignalKindGraceful, "", true),
		Status: domainRuntime.StepStatusPending,
	}}
	declared := domainStep.NewRunStep("Save", "save.sh", false, "", true)
	tests := map[string]struct {
		process *domainRuntime.Process
		steps   []domainStep.Step
		want    []domainRuntime.StepProgress
	}{
		"a known process":   {&domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7710, Birth: "1"}}}, nil, quit},
		"one not known yet": {nil, nil, quit},
		"the arrow has its steps": {
			&domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7710, Birth: "1"}}},
			[]domainStep.Step{declared},
			[]domainRuntime.StepProgress{{Step: declared, Status: domainRuntime.StepStatusPending}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.Send(t.Context(), setRuntimeStateCmd{
				ns: testNs(), state: domain.ArrowStateRunning, process: tc.process,
				exec: &domainRuntime.Execution{Method: domain.MethodExecute},
			})
			require.NoError(t, err)
			repo := launch.New(ax, assembles(assembler.ResolvedExecution{Steps: tc.steps}), reads(ax))

			require.NoError(t, repo.BeginStop(t.Context(), testNs()))

			got, err := ax.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Execution.Steps)
		})
	}
}

func opensGamePort() *runtimeMocks.MockAssembler {
	return &runtimeMocks.MockAssembler{
		AssembleFn: func(context.Context, domain.Namespace, string, map[string]string) (assembler.ResolvedExecution, error) {
			return assembler.ResolvedExecution{Opens: []string{"GAME_PORT"}, WorkDir: "/arrows/game"}, nil
		},
	}
}

func TestBegin_RecordsThePortsItOpensAndWhoStartedIt(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		begin func(ctx context.Context, l launch.Launch) error
		want  domainRuntime.Execution
	}{
		{
			name: "a person",
			begin: func(ctx context.Context, l launch.Launch) error {
				return l.BeginExecution(ctx, testNs(), "backup", nil)
			},
			want: domainRuntime.Execution{Method: "backup", Ports: []string{"GAME_PORT"}},
		},
		{
			name:  "Core, for another arrow",
			begin: func(ctx context.Context, l launch.Launch) error { return l.BeginService(ctx, testNs()) },
			want:  domainRuntime.Execution{Method: domain.MethodExecute, Ports: []string{"GAME_PORT"}, Service: true},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			runtimes := newTestAsynxRuntime(t)
			seedReadyRuntime(t, runtimes, testNs())

			require.NoError(t, tc.begin(t.Context(), launch.New(runtimes, opensGamePort(), absent)))

			got, err := runtimes.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			tc.want.ID = got.Execution.ID
			tc.want.WorkDir = "/arrows/game"
			tc.want.Steps = []domainRuntime.StepProgress{}
			assert.Equal(t, &tc.want, got.Execution)
		})
	}
}

func TestBeginService_Refused(
	t *testing.T,
) {
	missing := launch.New(newTestAsynxRuntime(t), errorAssembler(apperrors.ErrMissingVariable), absent)
	require.ErrorIs(t, missing.BeginService(t.Context(), testNs()), apperrors.ErrMissingVariable)

	notInstalled := launch.New(newTestAsynxRuntime(t), opensGamePort(), absent)
	require.ErrorIs(t, notInstalled.BeginService(t.Context(), testNs()), apperrors.ErrStateViolation)
}

func TestCheckExecution_SaysWhetherItCanBeginAndBeginsNothing(
	t *testing.T,
) {
	testCases := []struct {
		name string
		asm  *runtimeMocks.MockAssembler
		want error
	}{
		{name: "it can", asm: successAssembler()},
		{name: "its port is taken", asm: errorAssembler(apperrors.NewPortTaken("GAME_PORT", 25565)), want: apperrors.ErrPortTaken},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axRuntime := newTestAsynxRuntime(t)
			seedReadyRuntime(t, axRuntime, testNs())

			err := launch.New(axRuntime, tc.asm, absent).CheckExecution(t.Context(), testNs(), domain.MethodExecute, nil)

			require.ErrorIs(t, err, tc.want)
			row, err := axRuntime.Get(t.Context(), testNs().String())
			require.NoError(t, err)
			assert.Equal(t, domain.ArrowStateReady, row.State)
		})
	}
}

func TestBegin_OneRunIsAssembledAndBegunBeforeTheNext(
	t *testing.T,
) {
	axRuntime := newTestAsynxRuntime(t)
	seedReadyRuntime(t, axRuntime, testNs())
	assembling, goOn := make(chan struct{}, 2), make(chan struct{})
	states := make(chan domain.ArrowState, 2)
	repo := launch.New(axRuntime, &runtimeMocks.MockAssembler{
		AssembleFn: func(ctx context.Context, ns domain.Namespace, _ string, _ map[string]string) (assembler.ResolvedExecution, error) {
			assembling <- struct{}{}
			<-goOn
			row, err := axRuntime.Get(ctx, ns.String())
			states <- row.State
			return assembler.ResolvedExecution{}, err
		},
	}, absent)
	begun := make(chan error, 2)
	begin := func() { begun <- repo.BeginExecution(t.Context(), testNs(), domain.MethodExecute, nil) }

	go begin()
	<-assembling
	go begin()
	close(goOn)

	require.NoError(t, <-begun)
	require.ErrorIs(t, <-begun, apperrors.ErrStateViolation)
	assert.Equal(t, []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateRunning}, []domain.ArrowState{<-states, <-states})
}

func TestBegin_GivesUpWithItsCallerBeforeItsTurn(
	t *testing.T,
) {
	over, cancel := context.WithCancel(t.Context())
	cancel()
	repo := launch.New(newTestAsynxRuntime(t), errorAssembler(errors.New("assembled")), absent)
	testCases := map[string]func() error{
		"install":   func() error { return repo.BeginInstall(over, installOrder(testNs())) },
		"execution": func() error { return repo.BeginExecution(over, testNs(), domain.MethodExecute, nil) },
		"check":     func() error { return repo.CheckExecution(over, testNs(), domain.MethodExecute, nil) },
		"prepare":   func() error { return repo.Prepare(over, installOrder(testNs())) },
		"service":   func() error { return repo.BeginService(over, testNs()) },
		"stop":      func() error { return repo.BeginStop(over, testNs()) },
		"uninstall": func() error { return repo.BeginUninstall(over, testNs(), nil) },
		"update":    func() error { return repo.BeginUpdate(over, updateOrder(testNs(), "")) },
	}
	for name, begin := range testCases {
		t.Run(name, func(t *testing.T) { require.ErrorIs(t, begin(), context.Canceled) })
	}
}
