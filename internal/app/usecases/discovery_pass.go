package usecases

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
)

type discoveryPass func(
	ctx context.Context,
	emit func(discovery.Result),
) (discovery.Outcome, error)
