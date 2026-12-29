package advance

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func UsageOf(
	ctx context.Context,
	v vault.Vault,
	ns domain.Namespace,
) *diskusage.Usage {
	usage, err := v.Usage(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "arrow: disk usage not counted", "ns", ns, "err", err)
		return nil
	}
	return &usage
}
