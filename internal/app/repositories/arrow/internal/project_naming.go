package arrowinternal

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (r *reactions) projectNaming(
	ctx context.Context,
	arrow domain.Arrow,
	react func(
		ctx context.Context,
		arrow domain.Arrow,
	),
) error {
	if err := r.project(ctx, arrow, react); err != nil {
		return err
	}
	return r.keepNaming(ctx, arrow)
}

func (r *reactions) keepNaming(
	ctx context.Context,
	arrow domain.Arrow,
) error {
	if err := r.keepNamed(ctx, arrow); err != nil {
		return fmt.Errorf("catalog projection: what %s names: %w", arrow.Namespace, err)
	}
	return nil
}

func noReaction(
	context.Context,
	domain.Arrow,
) {
}
