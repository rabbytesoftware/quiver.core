package wizard

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func TestRun_Halted_NoFurtherStepBegins(
	t *testing.T,
) {
	exec := models.NewExecution(2)
	executed := 0
	r := newRunner(t, t.TempDir(), func(
		ctx context.Context,
		_ wizstep.Request,
		_ domainstep.DependenciesStep,
	) error {
		executed++
		exec.Emit(Event{Kind: EventKindPID, Process: programOf(42)})
		exec.Halt()
		exec.Uphold()
		<-ctx.Done()
		return ctx.Err()
	}, testExtractMaxBytes)
	req := newTestReq(domainstep.NewDependenciesStep("a"), domainstep.NewDependenciesStep("b"))

	outcome := r.runSteps(t.Context(), req, nil, exec)
	exec.Finish(outcome)

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, outcome)
	assert.Equal(t, 1, executed)
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, r.runSteps(t.Context(), req, nil, exec))
	assert.Equal(t, 1, executed)
}

func programOf(
	pid int,
) domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: pid, Birth: "1"}}}
}

type endedStop struct {
	left *domainRuntime.Process
}

func (s endedStop) Stop(
	_ context.Context,
	_ models.RunRequest,
	stopped *models.ExecutionImpl,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	stopped.Halt()
	exec.Leave(s.left)
	return domainRuntime.ExecutionOutcomeFailed
}

func TestStop_OnlyOneThatLeftTheProgramLetsTheRunGoOn(
	t *testing.T,
) {
	program := programOf(42)
	core, end := context.WithCancel(t.Context())
	end()
	tests := map[string]struct {
		ctx      context.Context
		left     *domainRuntime.Process
		answer   error
		want     domainRuntime.ExecutionOutcome
		executed int
	}{
		"the program goes on": {t.Context(), &program, nil, domainRuntime.ExecutionOutcomeSuccess, 1},
		"the program is over": {t.Context(), nil, nil, domainRuntime.ExecutionOutcomeCancelled, 0},
		"Core ends":           {core, &program, nil, domainRuntime.ExecutionOutcomeCancelled, 0},
		"nobody noted it":     {t.Context(), &program, assert.AnError, domainRuntime.ExecutionOutcomeCancelled, 0},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			executed := 0
			r := newRunner(t, t.TempDir(), func(
				context.Context,
				wizstep.Request,
				domainstep.DependenciesStep,
			) error {
				executed++
				return nil
			}, testExtractMaxBytes)
			r.stopping = endedStop{left: tc.left}
			req := newTestReq(domainstep.NewDependenciesStep("next"))
			req.ID = "the-run"
			exec := models.NewExecution(1)
			exec.Emit(Event{Kind: EventKindPID, Process: program})
			r.note(req, exec)

			stop := models.NewExecution(1)
			go func() { (<-stop.Events()).Answer(tc.answer) }()

			r.stop(tc.ctx, stopRequest(req), stop)

			assert.Equal(t, tc.want, r.runSteps(t.Context(), req, nil, exec))
			assert.Equal(t, tc.executed, executed)
		})
	}
}
