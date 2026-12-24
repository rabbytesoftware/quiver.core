package runtime

import (
	"context"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

type readRuntime func(
	ctx context.Context,
	ns string,
) (apidto.ArrowRuntimeDTO, error)
