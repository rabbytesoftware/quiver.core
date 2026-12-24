package acceptance

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

type Acceptance interface {
	Check(
		ctx context.Context,
		ns domain.Namespace,
		current *domain.Arrow,
		brought *domain.Arrow,
	) error
}

type acceptance struct {
	rows     Rows
	parentOf ParentOfFn
	platform domain.OS
}

func New(
	rows Rows,
	parentOf ParentOfFn,
	platform domain.OS,
) Acceptance {
	return &acceptance{rows: rows, parentOf: parentOf, platform: platform}
}

func (a *acceptance) Check(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	brought *domain.Arrow,
) error {
	extends := extendedBy(current, brought)
	if extends == nil {
		return nil
	}
	parents, err := a.parentsOf(ctx, ns, current, extends.Arrow)
	if err != nil {
		return fmt.Errorf("read the arrow %s extends: %w", ns, err)
	}
	if len(parents) == 0 {
		return nil
	}
	problems := extensionfit.ClosestFit(parents, *brought, a.platform)
	if len(problems) == 0 {
		return nil
	}
	return apperrors.NewExtensionNotAccepted(ns, problems)
}

func (a *acceptance) parentsOf(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	extended domain.Namespace,
) ([]domain.Arrow, error) {
	versions, err := a.rows.Versions(ctx, extended)
	if err != nil || current == nil || current.InstalledAt.IsZero() {
		return versions, err
	}
	parent, linked, err := a.parentOf(ctx, ns)
	if err != nil || !linked {
		return versions, err
	}
	at := slices.IndexFunc(versions, func(version domain.Arrow) bool { return version.Namespace == parent })
	if at < 0 {
		return versions, nil
	}
	return versions[at : at+1], nil
}

func extendedBy(
	current *domain.Arrow,
	brought *domain.Arrow,
) *domain.Extends {
	if current != nil && current.Extends != nil {
		return current.Extends
	}
	return brought.Extends
}
