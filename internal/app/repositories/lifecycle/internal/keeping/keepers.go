package keeping

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (k *Keeping) keepersOf(
	ctx context.Context,
	isAsked func(
		name domain.Namespace,
	) bool,
) ([]domain.Namespace, error) {
	rows, err := k.Rows.ListRows(ctx)
	if err != nil {
		return nil, fmt.Errorf("list rows: %w", err)
	}
	keeping := []domain.Namespace{}
	for _, row := range rows {
		doesKeep, err := k.doesKeep(ctx, row, isAsked)
		if err != nil {
			return nil, err
		}
		if !doesKeep {
			continue
		}
		keeping = append(keeping, row)
	}
	return keeping, nil
}

func (k *Keeping) doesKeep(
	ctx context.Context,
	row domain.Namespace,
	isAsked func(
		name domain.Namespace,
	) bool,
) (bool, error) {
	rt, err := k.States.GetRuntime(ctx, row)
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get runtime of %s: %w", row, err)
	}
	return rt != nil && isPresent(rt.State) && slices.ContainsFunc(rt.PendingDeps().KeptDeps, isAsked), nil
}

func (k *Keeping) isKept(
	ctx context.Context,
	ns domain.Namespace,
	besides domain.Namespace,
) (bool, error) {
	keeping, err := k.keepersOf(ctx, func(name domain.Namespace) bool { return name.Names(ns) })
	return slices.ContainsFunc(keeping, func(keeper domain.Namespace) bool { return keeper != besides }), err
}
