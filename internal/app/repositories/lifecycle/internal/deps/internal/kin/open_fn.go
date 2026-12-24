package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type OpenFn func(
	ctx context.Context,
	ns domain.Namespace,
) (done func(), err error)
