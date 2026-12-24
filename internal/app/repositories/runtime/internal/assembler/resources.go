package assembler

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type resources struct {
	vault     vault.Vault
	netbridge netbridge.Netbridge
	surfaces  SocketProvider
}

func (r resources) workDir(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	if r.vault == nil {
		return "", nil
	}
	return r.vault.WorkDir(ctx, ns)
}
