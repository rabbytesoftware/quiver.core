package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
)

type Ports interface {
	assembler.Ports
	Release(
		ctx context.Context,
		owner string,
	) error
}
