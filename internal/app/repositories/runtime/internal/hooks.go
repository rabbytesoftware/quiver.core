package runtimeinternal

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

// drainExecution translates one wizard execution's events into commands on the
// runtime aggregate and then ends it. It writes only while the aggregate is still
// running that execution: a stop or an update may take the arrow over mid-run,
// and from that point the events of the superseded run describe a run nobody is
// waiting on. Writing them anyway would land another execution's step progress
// — and its end — on the one that replaced it.
func drainExecution(
	ctx context.Context,
	exec wizardPkg.Execution,
	ns string,
	executionID string,
	method string,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) {
	report := drainEvents(ctx, exec, ns, executionID, hooks, axRuntime)
	finishExecution(ctx, exec, report, ns, executionID, method, hooks, axRuntime)
}

func drainEvents(
	ctx context.Context,
	exec wizardPkg.Execution,
	ns string,
	executionID string,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) drainReport {
	var report drainReport
	for evt := range exec.Events() {
		if report.superseded {
			continue
		}
		report.observe(evt)
		switch evt.Kind {
		case wizardPkg.EventKindStepStarted:
			report.superseded = sendStep(ctx, axRuntime, ns, executionID, evt.StepIndex, domainRuntime.StepStatusRunning, nil, "")
		case wizardPkg.EventKindStepCompleted:
			report.superseded = sendStep(ctx, axRuntime, ns, executionID, evt.StepIndex, domainRuntime.StepStatusCompleted, nil, evt.Note)
		case wizardPkg.EventKindStepFailed:
			report.superseded = sendStep(ctx, axRuntime, ns, executionID, evt.StepIndex, domainRuntime.StepStatusFailed, evt.Err, "")
		case wizardPkg.EventKindStepProgress:
			hooks.Progressed(ctx, domain.Namespace(ns))
		case wizardPkg.EventKindPID:
			report.superseded = sendPID(ctx, axRuntime, ns, executionID, evt)
		case wizardPkg.EventKindSurface:
			if evt.Surface == nil {
				continue
			}
			report.superseded = sendSurface(ctx, axRuntime, ns, executionID, *evt.Surface)
			report.surfaceReleased = false
			if !report.superseded {
				go probeSurface(ctx, hooks, axRuntime, ns, executionID, *evt.Surface,
					surfaceProbeInterval, surfaceProbeMaxInterval)
			}
		case wizardPkg.EventKindSurfaceClosed:
			report.superseded = closeSurface(ctx, hooks, axRuntime, ns, executionID)
			report.surfaceReleased = !report.superseded
		case wizardPkg.EventKindStillRunning:
			report.superseded = sendStillRunning(ctx, axRuntime, ns, executionID, evt.Outcome)
			report.stillRuns = true
		case wizardPkg.EventKindDetached:
			sendDetached(ctx, axRuntime, ns)
			report.superseded = true
		case wizardPkg.EventKindEnded:
		}
	}
	return report
}

func finishExecution(
	ctx context.Context,
	exec wizardPkg.Execution,
	report drainReport,
	ns string,
	executionID string,
	method string,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) {
	outcome := exec.Outcome()
	isNoLongerFollowed := report.stillRuns && outcome == domainRuntime.ExecutionOutcomeCancelled
	if report.superseded || isNoLongerFollowed {
		return
	}
	if !onEnd(ctx, hooks, axRuntime, ns, executionID, method, outcome) {
		return
	}
	if hooks.CloseSurface != nil && !report.surfaceReleased {
		hooks.CloseSurface(domain.Namespace(ns))
	}
	if method == domain.MethodUpdate {
		return
	}
	reconcileVersionBadge(ctx, hooks, ns)
}

// reconcileVersionBadge re-derives the outdated badge after an execution
// ends. EndExecution puts the arrow back at ready without consulting
// anything else, so an arrow whose catalog record still says a newer
// release exists reads ready until the next TTL-gated version check, up to
// an hour later.
//
// A re-derivation, not a fresh check: Arrow.Available already holds the
// answer, so this skips the network round trip and just re-projects it onto
// runtime state. An update's end is left to the update bracket, which
// re-derives the badge once its commit (or restore) has landed: read here,
// the row still names the target it is about to stamp, and the runtime would
// read outdated between the update and its commit.
//
// Runs unconditionally, regardless of outcome or method: the aggregate read
// is its own short-circuit. Called only after EndExecution's Send returns,
// so the dispatcher's per-aggregate ordering puts the ready broadcast before
// the outdated one that follows it.
func reconcileVersionBadge(
	ctx context.Context,
	hooks CatalogHooks,
	ns string,
) {
	if hooks.ReconcileVersionBadge == nil {
		return
	}
	if err := hooks.ReconcileVersionBadge(ctx, domain.Namespace(ns)); err != nil {
		slog.WarnContext(ctx, "runtime: reconcile version badge after execution", "ns", ns, "err", err)
	}
}

// sendStep reports whether the aggregate has moved on to another execution.
func sendStep(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns string,
	executionID string,
	stepIndex int,
	status domainRuntime.StepStatus,
	stepErr error,
	note string,
) bool {
	var errStr *string
	if stepErr != nil {
		s := stepErr.Error()
		errStr = &s
	}
	var noteStr *string
	if note != "" {
		noteStr = &note
	}
	err := sendRetryingConflicts(ctx, axRuntime, runtimecmds.AdvanceStep{
		Namespace:   domain.Namespace(ns),
		ExecutionID: executionID,
		StepIndex:   stepIndex,
		ToStatus:    status,
		Error:       errStr,
		Note:        noteStr,
	})
	if err == nil {
		return false
	}
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		slog.DebugContext(ctx, "runtime: step dropped, execution superseded", "ns", ns, "step", stepIndex)
		return true
	}
	slog.ErrorContext(ctx, "runtime: sendStep failed", "ns", ns, "step", stepIndex, "err", err)
	return false
}

func sendPID(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns string,
	executionID string,
	evt wizardPkg.Event,
) bool {
	err := sendRetryingConflicts(ctx, axRuntime, runtimecmds.RecordPID{
		Namespace:   domain.Namespace(ns),
		ExecutionID: executionID,
		PID:         evt.PID,
		StartedAt:   evt.StartedAt,
		OfStopped:   evt.OfStopped,
	})
	if err == nil {
		return false
	}
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		slog.DebugContext(ctx, "runtime: pid dropped, execution superseded", "ns", ns, "pid", evt.PID)
		return true
	}
	slog.ErrorContext(ctx, "runtime: sendPID failed", "ns", ns, "pid", evt.PID, "err", err)
	return false
}

func sendStillRunning(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns string,
	executionID string,
	stopOutcome domainRuntime.ExecutionOutcome,
) bool {
	err := sendRetryingConflicts(ctx, axRuntime, runtimecmds.EndExecution{
		Namespace:   domain.Namespace(ns),
		ExecutionID: executionID,
		Outcome:     stopOutcome,
		StillRuns:   true,
	})
	if err == nil {
		return false
	}
	slog.ErrorContext(ctx, "runtime: failed stop not recorded", "ns", ns, "err", err)
	return errors.Is(err, apperrors.ErrExecutionSuperseded)
}

// sendEndExecution reports whether the end actually landed on the aggregate.
// A superseded end, and a send that failed outright, both leave the runtime
// describing something other than the execution that just finished, so nothing
// downstream of the end should read the aggregate as if it had moved.
func sendEndExecution(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns string,
	executionID string,
	outcome domainRuntime.ExecutionOutcome,
) bool {
	err := sendRetryingConflicts(ctx, axRuntime, runtimecmds.EndExecution{
		Namespace:   domain.Namespace(ns),
		ExecutionID: executionID,
		Outcome:     outcome,
	})
	if err == nil {
		return true
	}
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		slog.DebugContext(ctx, "runtime: end dropped, execution superseded", "ns", ns, "outcome", outcome)
		return false
	}
	slog.ErrorContext(ctx, "runtime: sendEndExecution failed", "ns", ns, "outcome", outcome, "err", err)
	return false
}

// onEnd reports whether EndExecution committed.
func onEnd(
	ctx context.Context,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns string,
	executionID string,
	method string,
	outcome domainRuntime.ExecutionOutcome,
) bool {
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		stampCatalog(ctx, hooks, ns, method)
	}
	return sendEndExecution(ctx, axRuntime, ns, executionID, outcome)
}

// stampCatalog records what a succeeded lifecycle did to disk: install
// stamps the ref landing, uninstall clears it, execute stamps last-used.
// Writes happen before EndExecution commits so a lost shutdown loses both
// together (see repositories/container.go).
func stampCatalog(
	ctx context.Context,
	hooks CatalogHooks,
	ns string,
	method string,
) {
	nsVal := domain.Namespace(ns)

	switch method {
	case domain.MethodInstall:
		if err := hooks.MarkInstalled(ctx, nsVal, time.Now().UTC()); err != nil {
			slog.ErrorContext(ctx, "runtime: MarkInstalled failed", "ns", ns, "err", err)
		}
	case domain.MethodUninstall:
		if err := hooks.MarkUninstalled(ctx, nsVal); err != nil {
			slog.ErrorContext(ctx, "runtime: MarkUninstalled failed", "ns", ns, "err", err)
		}
	case domain.MethodExecute:
		if err := hooks.MarkLastUsed(ctx, nsVal, time.Now().UTC()); err != nil {
			slog.ErrorContext(ctx, "runtime: MarkLastUsed failed", "ns", ns, "err", err)
		}
	}
}

type Hooks interface {
	OnRuntimeEnded(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeEndedDurable(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeBegun(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeRecovered(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeDetached(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimePIDRecorded(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeSurfaceSet(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeOutdated(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeOutdatedCleared(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimeStepAdvanced(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
	OnRuntimePreinstalled(
		fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
	) error
}

type hooks struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
}

func NewHooks(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) Hooks {
	return &hooks{axRuntime: axRuntime}
}

func (h *hooks) OnRuntimeEnded(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	_, err := h.axRuntime.Subscribe(asynx.Topic("runtime.ended.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		fn(ctx, evt.Aggregate)
	})
	return err
}

func (h *hooks) OnRuntimeEndedDurable(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.ended.*", fn)
}

func (h *hooks) OnRuntimeBegun(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if err := h.onDurable("runtime.begun_beside.*", fn); err != nil {
		return err
	}
	return h.onDurable("runtime.begun.*", fn)
}

func (h *hooks) OnRuntimeRecovered(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.recovered.*", fn)
}

func (h *hooks) OnRuntimeDetached(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.detached.*", fn)
}

func (h *hooks) OnRuntimePIDRecorded(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.pid_recorded.*", fn)
}

func (h *hooks) OnRuntimeSurfaceSet(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.surface_set.*", fn)
}

func (h *hooks) OnRuntimeOutdated(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.outdated.*", fn)
}

func (h *hooks) OnRuntimeOutdatedCleared(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.outdated_cleared.*", fn)
}

func (h *hooks) OnRuntimeStepAdvanced(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.step_advanced.*", fn)
}

func (h *hooks) OnRuntimePreinstalled(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return h.onDurable("runtime.preinstalled.*", fn)
}

func (h *hooks) onDurable(
	topic string,
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	return bind.OnEvent(h.axRuntime, asynx.Topic(topic), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) error {
		fn(ctx, evt.Aggregate)
		return nil
	})
}
