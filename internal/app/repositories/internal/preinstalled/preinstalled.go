package preinstalled

import (
	"context"

	"github.com/char2cs/asynx"

	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func Preinstalled(
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	os domain.OS,
) []repoarrow.Option {
	if w == nil {
		return nil
	}

	return []repoarrow.Option{
		repoarrow.WithPreinstalledDetection(
			os,
			probe(w),
			runtime.MarkPreinstalled(axRuntime),
			runtime.ForgetPreinstalled(axRuntime),
		),
	}
}

func probe(
	w wizardPkg.Wizard,
) repoarrow.PreinstalledProbeFn {
	return func(
		ctx context.Context,
		ns domain.Namespace,
		steps domainStep.StepList,
		vars map[string]string,
	) error {
		return w.Probe(ctx, wizardPkg.RunRequest{
			Namespace: ns,
			Variables: vars,
			Steps:     steps,
		})
	}
}
