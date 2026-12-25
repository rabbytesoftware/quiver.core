package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func ProbeWith(
	w wizard.Wizard,
) PreinstalledProbeFn {
	return func(
		ctx context.Context,
		ns domain.Namespace,
		steps domainStep.StepList,
		vars map[string]string,
	) error {
		return w.Probe(ctx, wizard.RunRequest{
			Namespace: ns,
			Variables: vars,
			Steps:     steps,
		})
	}
}
