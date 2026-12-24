package acceptance

import (
	"context"
	"fmt"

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
	platform domain.OS
}

func New(
	rows Rows,
	platform domain.OS,
) Acceptance {
	return &acceptance{rows: rows, platform: platform}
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
	parents, err := a.rows.Versions(ctx, extends.Arrow)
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

func extendedBy(
	current *domain.Arrow,
	brought *domain.Arrow,
) *domain.Extends {
	if current != nil && current.Extends != nil {
		return current.Extends
	}
	return brought.Extends
}
