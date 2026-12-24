package cleanup

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type LetGoFn func(
	ctx context.Context,
	dependency domain.Namespace,
	isNamed IsNamedFn,
)
