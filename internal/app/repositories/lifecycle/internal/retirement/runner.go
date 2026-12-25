package retirement

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runner interface {
	BeginStop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginUninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
}
