//go:build integration

package kit

import "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"

type crashingExecution struct {
	wizard.Execution
	heard chan wizard.Event
}

func hearUntilCrash(
	exec wizard.Execution,
	crashed <-chan struct{},
) wizard.Execution {
	e := &crashingExecution{Execution: exec, heard: make(chan wizard.Event)}
	go e.hear(crashed)
	return e
}

func (e *crashingExecution) Events() <-chan wizard.Event {
	return e.heard
}

func (e *crashingExecution) hear(
	crashed <-chan struct{},
) {
	for ev := range e.Execution.Events() {
		select {
		case <-crashed:
			return
		case e.heard <- ev:
		}
	}
	select {
	case <-crashed:
	default:
		close(e.heard)
	}
}
