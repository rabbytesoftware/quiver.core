package program

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const patience = 30 * time.Second

var errStillRuns = errors.New("the program still runs")

func End(
	ctx context.Context,
	w wizardPkg.Wizard,
	rt domainRuntime.ArrowRuntime,
) error {
	run := runWithProgram(rt.Execution)
	if run == nil {
		return nil
	}
	limited, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	exec := w.Start(limited, wizardPkg.RunRequest{
		Namespace: rt.Ref,
		Method:    domain.MethodStop,
		Stops:     run.ID,
		PID:       run.PID,
		StartedAt: run.StartedAt,
		Steps:     []domainStep.Step{domainStep.NewSignalStep("end the program", domainStep.SignalKindKill, "", true)},
	})
	reason := errStillRuns
	for evt := range exec.Events() {
		if evt.Kind == wizardPkg.EventKindStepFailed {
			reason = evt.Err
		}
		if evt.Kind == wizardPkg.EventKindStillRunning {
			return fmt.Errorf("end program %d: %w", run.PID, reason)
		}
	}
	return nil
}

func runWithProgram(
	run *domainRuntime.Execution,
) *domainRuntime.Execution {
	if run != nil && run.Stopping != nil {
		run = run.Stopping
	}
	if run == nil || run.PID <= 0 {
		return nil
	}
	return run
}
