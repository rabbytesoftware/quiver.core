//go:build integration

package kit

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type pidRegistry struct {
	mu   sync.Mutex
	pids map[string]domainRuntime.ProcessID
	all  []domainRuntime.Process

	recorded chan struct{}
}

func newPIDRegistry() *pidRegistry {
	return &pidRegistry{pids: make(map[string]domainRuntime.ProcessID), recorded: make(chan struct{}, 1)}
}

func (r *pidRegistry) record(
	ns string,
	process domainRuntime.Process,
) {
	if !process.IsIdentified() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pids[ns] = process.ProcessID
	r.all = append(r.all, process)
	select {
	case r.recorded <- struct{}{}:
	default:
	}
}

// get returns the most recently recorded PID for ns, if any.
func (r *pidRegistry) get(
	ns string,
) domainRuntime.ProcessID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pids[ns]
}

func (r *pidRegistry) snapshot() []domainRuntime.Process {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.all)
}

// pidCapturingWizard wraps a real wizard.Wizard to observe every spawned
// process's PID synchronously off its own event stream, since the app
// layer's RecordPID command can be silently dropped by a racing _stop (see
// hooks.go's sendPID). Only non-one-shot methods are recorded, since those
// are the only ones wizard.Shutdown doesn't already cancel on its own.
type pidCapturingWizard struct {
	wizard.Wizard
	pids *pidRegistry
}

// newPIDCapturingWizard wraps w so BuildEnv can pass the result to app.New
// in place of the real engine-built wizard, before any execution starts.
func newPIDCapturingWizard(w wizard.Wizard, pids *pidRegistry) wizard.Wizard {
	return &pidCapturingWizard{Wizard: w, pids: pids}
}

func (w *pidCapturingWizard) Start(
	ctx context.Context,
	req wizard.RunRequest,
) wizard.Execution {
	exec := w.Wizard.Start(ctx, req)
	if !isWatched(req) {
		return exec
	}
	return &pidSniffingExecution{
		Execution: exec,
		ns:        req.Namespace.String(),
		pids:      w.pids,
	}
}

func isWatched(
	req wizard.RunRequest,
) bool {
	req.Steps = nil
	return !wizard.EndsWithCore(req)
}

func (w *pidCapturingWizard) Attach(
	ctx context.Context,
	process domainRuntime.Process,
) wizard.Execution {
	w.pids.record(strconv.Itoa(process.PID), process)
	return w.Wizard.Attach(ctx, process)
}

// pidSniffingExecution proxies Execution.Events() through a forwarding
// goroutine that records EventKindPID synchronously before passing every
// event on untouched, so the real consumer (the runtime repository's
// drainExecution) sees exactly the stream it always did — this is purely an
// observer, never a filter.
type pidSniffingExecution struct {
	wizard.Execution
	ns   string
	pids *pidRegistry

	once sync.Once
	teed chan wizard.Event
}

func (e *pidSniffingExecution) Events() <-chan wizard.Event {
	e.once.Do(func() {
		e.teed = make(chan wizard.Event, 16)
		go e.forward()
	})
	return e.teed
}

func (e *pidSniffingExecution) forward() {
	defer close(e.teed)
	for ev := range e.Execution.Events() {
		e.observe(ev)
		e.teed <- ev
	}
}

func (e *pidSniffingExecution) observe(
	ev wizard.Event,
) {
	if ev.Kind == wizard.EventKindPID {
		e.pids.record(e.ns, ev.Process)
	}
}

// pidWaitTimeout bounds how long killSurvivingProcesses waits for a Running
// namespace's PID to land in pids before giving up on it.
const pidWaitTimeout = 2 * time.Second

// killSurvivingProcesses force-kills any still-alive OS process pids knows
// about: an _execute or custom-method process is meant to outlive a
// production shutdown, so wizard.Shutdown never asks it to exit, but a
// finished test still needs it gone.
func killSurvivingProcesses(
	states *stateWatcher,
	pids *pidRegistry,
	wiz wizard.Wizard,
) {
	waitForPendingPIDs(states, pids, wiz, pidWaitTimeout)
	killRecorded(pids, wiz)
}

func killRecorded(
	pids *pidRegistry,
	wiz wizard.Wizard,
) {
	for _, process := range pids.snapshot() {
		if !isAlive(wiz, process.ProcessID) {
			continue
		}
		KillGroup(process.Group)
		KillGroup(process.PID)
	}
}

func waitForPendingPIDs(
	states *stateWatcher,
	pids *pidRegistry,
	wiz wizard.Wizard,
	timeout time.Duration,
) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	isUnknown := func(ns string) bool { return !isAlive(wiz, pids.get(ns)) }
	changed, leave := states.subscribe()
	defer leave()
	for slices.ContainsFunc(states.namespacesInState(domain.ArrowStateRunning), isUnknown) {
		if !isTold(ctx, changed, pids.recorded) {
			return
		}
	}
}

func isTold(
	ctx context.Context,
	changed <-chan struct{},
	recorded <-chan struct{},
) bool {
	select {
	case <-changed:
		return true
	case <-recorded:
		return true
	case <-ctx.Done():
		return false
	}
}

func isAlive(
	wiz wizard.Wizard,
	process domainRuntime.ProcessID,
) bool {
	return wiz.Living(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: process}}) != nil
}
