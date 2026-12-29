//go:build integration

package kit

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type crashingWizard struct {
	wizard.Wizard
	crashed <-chan struct{}
}

func (w *crashingWizard) Start(
	ctx context.Context,
	req wizard.RunRequest,
) wizard.Execution {
	return hearUntilCrash(w.Wizard.Start(ctx, req), w.crashed)
}

func (w *crashingWizard) Resume(
	ctx context.Context,
	req wizard.RunRequest,
) wizard.Execution {
	return hearUntilCrash(w.Wizard.Resume(ctx, req), w.crashed)
}
