package keepusage

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func KeepUsage(
	cat Catalog,
) func(ctx context.Context, rt domainRuntime.ArrowRuntime) {
	return func(_ context.Context, rt domainRuntime.ArrowRuntime) {
		keepAfter(cat, rt)
	}
}

func keepAfter(
	cat Catalog,
	rt domainRuntime.ArrowRuntime,
) {
	if !changedItsFolder(rt.LastReturn) {
		return
	}
	go keep(context.Background(), cat, rt.Ref)
}

func keep(
	ctx context.Context,
	cat Catalog,
	ns domain.Namespace,
) {
	usage, err := cat.MeasureUsage(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "usage: not measured after a run", "ns", ns, "err", err)
		return
	}
	if err := cat.RecordUsage(ctx, ns, usage); err != nil {
		slog.WarnContext(ctx, "usage: not recorded after a run", "ns", ns, "err", err)
	}
}

func changedItsFolder(
	ended *domainRuntime.Return,
) bool {
	if ended == nil || ended.Outcome != domainRuntime.ExecutionOutcomeSuccess {
		return false
	}
	return ended.Method == domain.MethodInstall || ended.Method == domain.MethodUpdate
}
