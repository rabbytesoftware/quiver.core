package runtime_test

import (
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type heldExecution struct {
	wizardPkg.Execution
	release <-chan struct{}
}

func (e heldExecution) Events() <-chan wizardPkg.Event {
	<-e.release
	return e.Execution.Events()
}
