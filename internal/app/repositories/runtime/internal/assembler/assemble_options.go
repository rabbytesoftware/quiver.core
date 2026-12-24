package assembler

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type assembleOptions struct {
	targetRef     string
	manifest      *domain.Arrow
	claimsNothing bool
}

func assembleOptionsOf(
	opts []AssembleOption,
) assembleOptions {
	var options assembleOptions
	for _, apply := range opts {
		apply(&options)
	}
	return options
}

func (o assembleOptions) arrowOf(
	ctx context.Context,
	ns domain.Namespace,
	getArrow GetArrowFn,
) (*domain.Arrow, error) {
	if o.manifest != nil {
		return o.manifest, nil
	}
	return getArrow(ctx, ns)
}

func (o assembleOptions) resourcesOf(
	a *assemblerService,
) resources {
	if !o.claimsNothing {
		return resources{vault: a.vault, netbridge: a.netbridge, surfaces: a.surfaces}
	}
	if a.vault == nil {
		return resources{}
	}
	return resources{vault: unmadeWorkDirs{Vault: a.vault}}
}
