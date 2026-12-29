// Package lifecycle decides when a runtime method has finished.
//
// It consumes the runtime WebSocket event stream and reports the terminal
// result. It does no rendering: the CLI draws every command through
// internal/cli/tui, and a second renderer here is what let install and list
// drift into two different looks.
package lifecycle

import (
	"context"
	"fmt"
	"slices"
	"strings"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

// Result is the terminal outcome of one method execution.
type Result struct {
	Outcome    string // success | failed | cancelled
	State      string // arrow state after the run
	FailedStep *apidto.StepProgressDTO
	Steps      []apidto.StepProgressDTO
}

// MatchesMethod reports whether a runtime-recorded method name refers to the
// CLI-invoked method. The daemon records built-ins with an underscore prefix
// and the CLI's "run" invokes the manifest's "execute".
func MatchesMethod(recorded, invoked string) bool {
	r := strings.TrimPrefix(recorded, "_")
	i := strings.TrimPrefix(invoked, "_")
	if i == "run" {
		i = "execute"
	}
	return strings.EqualFold(r, i)
}

func Wait(
	ctx context.Context,
	events <-chan apidto.ArrowRuntimeDTO,
	method string,
	previous apidto.ArrowRuntimeDTO,
	onEvent func(apidto.ArrowRuntimeDTO),
) (Result, error) {
	w := waiter{method: method, previous: previous, onEvent: onEvent}
	for {
		evt, err := w.next(ctx, events)
		if err != nil {
			return Result{}, err
		}
		if res, done := w.terminal(evt); done {
			return res, nil
		}
	}
}

type waiter struct {
	method   string
	previous apidto.ArrowRuntimeDTO
	onEvent  func(
		apidto.ArrowRuntimeDTO,
	)
	// began records an event showing a run of method active. It tells this
	// run's return apart from the previous one on a daemon whose returns
	// carry no execution ID.
	began bool
}

func (w *waiter) next(
	ctx context.Context,
	events <-chan apidto.ArrowRuntimeDTO,
) (apidto.ArrowRuntimeDTO, error) {
	select {
	case <-ctx.Done():
		return apidto.ArrowRuntimeDTO{}, fmt.Errorf("lifecycle: waiting for %s: %w", w.method, ctx.Err())
	case evt, open := <-events:
		return w.received(evt, open)
	}
}

func (w *waiter) received(
	evt apidto.ArrowRuntimeDTO,
	open bool,
) (apidto.ArrowRuntimeDTO, error) {
	if !open {
		return evt, fmt.Errorf("lifecycle: event stream closed before %s completed", w.method)
	}
	w.began = w.began || RunOf(evt, w.method) != nil
	if w.onEvent != nil {
		w.onEvent(evt)
	}
	return evt, nil
}

// terminal checks whether an event carries this run's return.
func (w *waiter) terminal(
	evt apidto.ArrowRuntimeDTO,
) (Result, bool) {
	if w.isEnd(evt.LastSideReturn, w.previous.LastSideReturn) {
		return resultOf(evt.State, evt.LastSideReturn), true
	}
	if !w.isGoing(evt.ActiveRun) && w.isEnd(evt.LastReturn, w.previous.LastReturn) {
		return resultOf(evt.State, evt.LastReturn), true
	}
	return Result{}, false
}

func (w *waiter) isGoing(
	run *apidto.RunRecordDTO,
) bool {
	return run != nil && MatchesMethod(run.Method, w.method)
}

func (w *waiter) isEnd(
	ret *apidto.ReturnDTO,
	previous *apidto.ReturnDTO,
) bool {
	if ret == nil || !MatchesMethod(ret.Method, w.method) {
		return false
	}
	if previous == nil || ret.ExecutionID != previous.ExecutionID {
		return true
	}
	return ret.ExecutionID == "" && w.began
}

func RunOf(
	evt apidto.ArrowRuntimeDTO,
	method string,
) *apidto.RunRecordDTO {
	for _, run := range []*apidto.RunRecordDTO{evt.SideRun, evt.ActiveRun} {
		if run != nil && MatchesMethod(run.Method, method) {
			return run
		}
	}
	return nil
}

func resultOf(
	state string,
	ret *apidto.ReturnDTO,
) Result {
	res := Result{Outcome: ret.Outcome, State: state, Steps: ret.Steps}
	failed := slices.IndexFunc(ret.Steps, func(
		step apidto.StepProgressDTO,
	) bool {
		return step.Status == "failed"
	})
	if failed >= 0 {
		res.FailedStep = &ret.Steps[failed]
	}
	return res
}

// UntitledStep is rendered when a manifest step has no title.
const UntitledStep = "[untitled step]"

// StepTitle returns the step's display title.
func StepTitle(s apidto.StepProgressDTO) string {
	if s.Title == "" {
		return UntitledStep
	}
	return s.Title
}
