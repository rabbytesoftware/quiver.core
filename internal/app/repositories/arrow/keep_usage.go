package arrow

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type KeepUsage struct {
	cat     UsageRecorder
	running shutdown.Group
}

func NewKeepUsage(
	cat UsageRecorder,
) *KeepUsage {
	return &KeepUsage{cat: cat, running: shutdown.NewGroup()}
}

func (k *KeepUsage) AfterRun(
	ctx context.Context,
	ended domainRuntime.ArrowRuntime,
) {
	if !changedItsFolder(ended.LastReturn) {
		return
	}
	k.running.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		k.record(ctx, ended.Ref)
	})
}

func (k *KeepUsage) AfterAdding(
	_ context.Context,
	_ domain.Namespace,
	arrow domain.Arrow,
) error {
	k.afterAdoption(arrow)
	return nil
}

func (k *KeepUsage) AfterAdvancing(
	_ context.Context,
	_ domain.Namespace,
	arrow *domain.Arrow,
) error {
	k.afterAdoption(*arrow)
	return nil
}

func (k *KeepUsage) afterAdoption(
	arrow domain.Arrow,
) {
	isMeasured := arrow.Usage != nil && !arrow.Usage.MeasuredAt.Before(arrow.InstalledAt)
	if arrow.InstalledAt.IsZero() || isMeasured {
		return
	}
	k.running.Go(context.Background(), func(ctx context.Context) {
		k.record(ctx, arrow.Namespace)
	})
}

func (k *KeepUsage) Shutdown(
	ctx context.Context,
) error {
	return k.running.Stop(ctx)
}

func (k *KeepUsage) record(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := k.cat.RecordUsage(ctx, ns); err != nil {
		slog.WarnContext(ctx, "usage: not kept", "ns", ns, "err", err)
	}
}

func changedItsFolder(
	ended *domainRuntime.Return,
) bool {
	if !ended.Succeeded() {
		return false
	}
	return ended.Method == domain.MethodInstall || ended.Method == domain.MethodUpdate
}
