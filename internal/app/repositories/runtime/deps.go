package runtime

import (
	"context"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type GetArrowFn func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error)

type MarkInstalledFn func(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error

type MarkUninstalledFn func(
	ctx context.Context,
	ns domain.Namespace,
) error

type MarkLastUsedFn func(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error

type HasDependentsFn func(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error)

type ListArrowsFn func(ctx context.Context) ([]models.ArrowView, error)

// ListRuntimeAggregatesFn returns the namespaces of every runtime aggregate
// that currently has events in the runtime event store.
type ListRuntimeAggregatesFn func(ctx context.Context) ([]domain.Namespace, error)

// RefreshManifestFn resolves ns's manifest again from its host, at the
// release the method is running — the installed one for an install, the
// update's target for an update — and stages it on the row.
type RefreshManifestFn func(
	ctx context.Context,
	ns domain.Namespace,
	method string,
) error

type ParentOfFn = assembler.ParentOfFn

func sensitivityOf(
	getArrow GetArrowFn,
) func(ctx context.Context, ns domain.Namespace) func(variable string) bool {
	return func(ctx context.Context, ns domain.Namespace) func(string) bool {
		arrow, err := getArrow(ctx, ns)
		if err != nil {
			slog.WarnContext(ctx, "runtime: every variable is taken for a secret", "ns", ns, "err", err)
			return func(string) bool { return true }
		}
		return arrow.IsSensitive
	}
}
