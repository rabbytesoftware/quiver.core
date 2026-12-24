package runtimeinternal

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (d *drain) stampCatalog(
	ctx context.Context,
) {
	d.stampAt(ctx, time.Now().UTC())
}

func (d *drain) stampAt(
	ctx context.Context,
	at time.Time,
) {
	d.putOff(ctx, "stamp in the catalog", d.stamp(ctx, at), func(ctx context.Context) { d.stampAt(ctx, at) })
}

func (d *drain) removePrintout(
	ctx context.Context,
) {
	if d.method != domain.MethodUninstall || d.hooks.Printout == nil {
		return
	}
	d.hooks.Printout.Remove(ctx, d.ns)
}

func (d *drain) stamp(
	ctx context.Context,
	at time.Time,
) error {
	switch d.method {
	case domain.MethodInstall:
		return d.hooks.MarkInstalled(ctx, d.ns, at)
	case domain.MethodUninstall:
		return d.hooks.MarkUninstalled(ctx, d.ns)
	case domain.MethodExecute:
		return d.hooks.MarkLastUsed(ctx, d.ns, at)
	default:
		return nil
	}
}
