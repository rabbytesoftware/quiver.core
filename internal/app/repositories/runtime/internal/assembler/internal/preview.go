package assemblerinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func (r *resolver) Preview(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	steps []domainStep.Step,
	userVars map[string]string,
) (map[string]string, error) {
	preview := *r
	preview.isPreview = true
	preview.surfaces = nil
	return preview.Resolve(ctx, ns, arrow, method, steps, userVars)
}
