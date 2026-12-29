package runtime_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type heldWizard struct {
	wizardPkg.Wizard
	release chan struct{}
	run     wizardPkg.Execution
}

func (w *heldWizard) Start(
	ctx context.Context,
	req wizardPkg.RunRequest,
) wizardPkg.Execution {
	exec := w.Wizard.Start(ctx, req)
	if req.Method != domain.MethodExecute {
		return exec
	}
	w.run = exec
	if w.release == nil {
		return exec
	}
	return heldExecution{Execution: exec, release: w.release}
}
