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
	CheckStranded(
		ctx context.Context,
		parent domain.Namespace,
		brought *domain.Arrow,
	) error
}

type acceptance struct {
	rows     Rows
	links    Links
	platform domain.OS
}

func New(
	rows Rows,
	links Links,
	platform domain.OS,
) Acceptance {
	return &acceptance{rows: rows, links: links, platform: platform}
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
	if a.links == nil {
		return versions, nil
	}
	parent, linked, err := a.links.ParentOf(ctx, ns)
	if err != nil || !linked {
		return versions, err
	}
	at := slices.IndexFunc(versions, func(version domain.Arrow) bool { return version.Namespace == parent })
	if at < 0 {
		return versions, nil
	}
	return versions[at : at+1], nil
}

func (a *acceptance) CheckStranded(
	ctx context.Context,
	parent domain.Namespace,
	brought *domain.Arrow,
) error {
	if a.links == nil {
		return nil
	}
	linked, err := a.links.ExtensionsOf(ctx, parent)
	if err != nil {
		return fmt.Errorf("read the extensions of %s: %w", parent, err)
	}
	stranded := &apperrors.StrandedError{}
	for _, ns := range linked {
		problems, err := a.problemsWith(ctx, ns, *brought)
		if err != nil {
			return err
		}
		stranded = stranded.With(ns, problems)
	}
	return stranded.OrNil()
}

func (a *acceptance) problemsWith(
	ctx context.Context,
	ns domain.Namespace,
	parent domain.Arrow,
) ([]extensionfit.Problem, error) {
	stays, err := a.links.StaysInstalled(ctx, ns)
	if err != nil || !stays {
		return nil, err
	}
	versions, err := a.rows.Versions(ctx, ns.BareNamespace())
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ns, err)
	}
	at := slices.IndexFunc(versions, func(version domain.Arrow) bool { return version.Namespace == ns })
	if at < 0 || versions[at].Extends == nil {
		return nil, nil
	}
	parent.Namespace = versions[at].Extends.Arrow
	return extensionfit.ExtensionFit(parent, versions[at], a.platform), nil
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
