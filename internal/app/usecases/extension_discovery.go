package usecases

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extensionwords"
)

func (d *discoveryUsecase) StartExtensions(
	ctx context.Context,
	q discovery.ExtensionQuery,
) (Job, error) {
	if err := extensionwords.Require(q.Parent, q.Text); err != nil {
		return Job{}, fmt.Errorf("discover: %w", err)
	}
	return d.begin(ctx, q.Text, func(
		ctx context.Context,
		emit func(discovery.Result),
	) (discovery.Outcome, error) {
		return d.pipeline.DiscoverExtensions(ctx, q, emit)
	})
}
