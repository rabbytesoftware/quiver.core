package assembler

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type assembleOptions struct {
	targetRef     string
	manifest      *domain.Arrow
	claimsNothing bool
	recorded      *domainRuntime.Execution
}

func assembleOptionsOf(
	opts []AssembleOption,
) (options assembleOptions) {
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

func (o assembleOptions) resolverOf(
	variables assemblerinternal.Variables,
) resolveFn {
	if o.claimsNothing {
		return variables.Preview
	}
	return variables.Resolve
}
