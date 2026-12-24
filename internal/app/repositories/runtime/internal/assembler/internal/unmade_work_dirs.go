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
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	return u.WorkDirPath(ns)
}
