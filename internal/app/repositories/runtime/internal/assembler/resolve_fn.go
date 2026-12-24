package assembler

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type resolveFn func(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	steps []domainStep.Step,
	userVars map[string]string,
) (map[string]string, error)
