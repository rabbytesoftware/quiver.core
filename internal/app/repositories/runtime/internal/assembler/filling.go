package assembler

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type filling struct {
	resolve resolveFn
	awaited func(
		ctx context.Context,
		target domain.Target,
	) []domain.Namespace
}

func awaitsNobody(
	context.Context,
	domain.Target,
) []domain.Namespace {
	return nil
}

func (a *assemblerService) withoutRow(
	ctx context.Context,
	target domain.Target,
) (awaited []domain.Namespace) {
	for _, edge := range slices.Concat(target.Tools, target.Services) {
		if _, err := a.getDepArrow(ctx, edge.Namespace); !isNotFound(err) {
			continue
		}
		awaited = append(awaited, edge.Namespace)
	}
	return awaited
}
