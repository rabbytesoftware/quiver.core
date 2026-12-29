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
		go exec.Halt()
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
	program := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42, Birth: "1"}}}
	tests := map[string]struct {
		left     *domainRuntime.Process
		want     domainRuntime.ExecutionOutcome
		executed int
	}{
		"the program goes on": {&program, domainRuntime.ExecutionOutcomeSuccess, 1},
		"the program is over": {nil, domainRuntime.ExecutionOutcomeCancelled, 0},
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

			r.stop(t.Context(), stopRequest(req), models.NewExecution(1))

			assert.Equal(t, tc.want, r.runSteps(t.Context(), req, nil, exec))
			assert.Equal(t, tc.executed, executed)
		})
	}
}
