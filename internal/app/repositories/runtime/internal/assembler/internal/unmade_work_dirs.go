package assemblerinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type unmadeWorkDirs struct {
	vault.Vault
}

func (u unmadeWorkDirs) WorkDir(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	return u.WorkDirPath(ctx, ns)
}
