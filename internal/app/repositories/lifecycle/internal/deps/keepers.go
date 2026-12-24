package deps

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type keepers struct {
	arrow   Arrow
	runtime Runtime
}

func (k *keepers) of(
	ctx context.Context,
	isAsked func(
		name domain.Namespace,
	) bool,
) ([]domain.Namespace, error) {
	rows, err := k.arrow.ListRows(ctx)
	if err != nil {
		return nil, fmt.Errorf("list rows: %w", err)
	}
	keeping := []domain.Namespace{}
	for _, row := range rows {
		rt, err := k.runtime.GetRuntime(ctx, row)
		if err != nil {
			return nil, fmt.Errorf("get runtime of %s: %w", row, err)
		}
		if rt == nil || !isPresent(rt.State) || !slices.ContainsFunc(rt.PendingDeps().KeptDeps, isAsked) {
			continue
		}
		keeping = append(keeping, row)
	}
	return keeping, nil
}
