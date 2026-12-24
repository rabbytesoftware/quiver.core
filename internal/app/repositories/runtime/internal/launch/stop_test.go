package launch_test

import (
	"context"
	"errors"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/launch"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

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
