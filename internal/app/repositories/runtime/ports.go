package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/exposure"
)

type Ports interface {
	assembler.Ports
	exposure.Ports
	Release(
		ctx context.Context,
		owner string,
	) error
	Forwards() bool
}
