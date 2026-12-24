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
	rows, err := a.rows.ListRepository(ctx, extends.Arrow)
	if err != nil {
		return fmt.Errorf("read the arrow %s extends: %w", ns, err)
	}
	problems := a.problemsWithAll(versionsOf(extends.Arrow, rows), *brought)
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

func versionsOf(
	parent domain.Namespace,
	rows []domain.Arrow,
) (versions []domain.Arrow) {
	for _, row := range rows {
		if row.Namespace.BareNamespace() != parent {
			continue
		}
		versions = append(versions, row)
	}
	return versions
}

func (a *acceptance) problemsWithAll(
	parents []domain.Arrow,
	extension domain.Arrow,
) (fewest []extensionfit.Problem) {
	for i, parent := range parents {
		problems := extensionfit.ExtensionFit(parent, extension, a.platform)
		if i == 0 || len(problems) < len(fewest) {
			fewest = problems
		}
	}
	return fewest
}
