package removal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Uninstaller interface {
	BeginUninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	AwaitUninstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
