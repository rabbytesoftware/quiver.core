package admission

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

type Admission interface {
	Choosing
	Joining
}

type admission struct {
	rows     Rows
	states   States
	links    Links
	platform domain.OS
}

func New(
	rows Rows,
	states States,
	links Links,
	platform domain.OS,
) Admission {
	return &admission{rows: rows, states: states, links: links, platform: platform}
}

func (a *admission) Choose(
	ctx context.Context,
	ns domain.Namespace,
) (release domain.Arrow, parent domain.Namespace, err error) {
	row, err := a.rows.Get(ctx, ns)
	if err != nil {
		return domain.Arrow{}, "", fmt.Errorf("read %s: %w", ns, err)
	}
	if row.Extends == nil {
		return domain.Arrow{}, "", fmt.Errorf("%s extends nothing: %w", ns, apperrors.ErrStateViolation)
	}
	installed, err := a.requireParents(ctx, row.Extends.Arrow)
	if err != nil {
		return domain.Arrow{}, "", err
	}
	release, err = a.releaseFor(ctx, ns, *row, installed)
	if err != nil {
		return domain.Arrow{}, "", err
	}
	return release, installed[a.accepting(installed, release)].Namespace, nil
}

func (a *admission) Stands(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	row, err := a.rows.Get(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", ns, err)
	}
	parent, linked, err := a.links.ParentOf(ctx, ns)
	if err != nil || !linked || row.Extends == nil {
		return false, err
	}
	installed, err := a.installedParents(ctx, row.Extends.Arrow)
	if err != nil {
		return false, err
	}
	recorded := slices.DeleteFunc(installed, func(version domain.Arrow) bool { return version.Namespace != parent })
	return a.accepting(recorded, *row) >= 0, nil
}

func (a *admission) releaseFor(
	ctx context.Context,
	ns domain.Namespace,
	row domain.Arrow,
	installed []domain.Arrow,
) (domain.Arrow, error) {
	fits := a.accepting(installed, row) >= 0
	if fits && row.Available == nil {
		return row, nil
	}
	read := []domain.Arrow{}
	newest, err := a.rows.NewestAccepted(ctx, ns, func(extension domain.Arrow) bool {
		read = append(read, extension)
		return a.accepting(installed, extension) >= 0
	})
	if err != nil && !fits {
		return domain.Arrow{}, fmt.Errorf("look for a release of %s that fits: %w", ns, err)
	}
	if err != nil {
		slog.WarnContext(ctx, "install: the releases ahead cannot be read, installing the recorded one", "ns", ns, "err", err)
		return row, nil
	}
	if newest != nil {
		return *newest, nil
	}
	if fits {
		return row, nil
	}
	return domain.Arrow{}, a.refusal(ns, installed, append(read, row)[0])
}

func (a *admission) Join(
	ctx context.Context,
	ns domain.Namespace,
	parent domain.Namespace,
) (undo func(
	ctx context.Context,
) error, err error,
) {
	before, wasLinked, err := a.links.ParentOf(ctx, ns)
	if err != nil {
		return nil, err
	}
	undo = func(ctx context.Context) error { return a.relink(ctx, ns, before, wasLinked) }
	return undo, a.links.LinkExtension(ctx, ns, parent)
}

func (a *admission) relink(
	ctx context.Context,
	ns domain.Namespace,
	before domain.Namespace,
	wasLinked bool,
) error {
	if !wasLinked {
		return a.links.UnlinkExtension(ctx, ns)
	}
	return a.links.LinkExtension(ctx, ns, before)
}

func (a *admission) Leave(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return a.links.UnlinkExtension(ctx, ns)
}

func (a *admission) refusal(
	ns domain.Namespace,
	installed []domain.Arrow,
	extension domain.Arrow,
) error {
	return apperrors.NewExtensionNotAccepted(ns, extensionfit.ClosestFit(installed, extension, a.platform))
}

func (a *admission) accepting(
	installed []domain.Arrow,
	extension domain.Arrow,
) int {
	return slices.IndexFunc(installed, func(parent domain.Arrow) bool {
		return len(extensionfit.ExtensionFit(parent, extension, a.platform)) == 0
	})
}

func (a *admission) requireParents(
	ctx context.Context,
	bare domain.Namespace,
) ([]domain.Arrow, error) {
	installed, err := a.installedParents(ctx, bare)
	if err != nil {
		return nil, err
	}
	if len(installed) == 0 {
		return nil, apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{bare})
	}
	return installed, nil
}

func (a *admission) installedParents(
	ctx context.Context,
	bare domain.Namespace,
) ([]domain.Arrow, error) {
	versions, err := a.rows.ParentVersions(ctx, bare)
	if err != nil {
		return nil, fmt.Errorf("read the versions of %s: %w", bare, err)
	}
	parents := []domain.Arrow{}
	for _, version := range versions {
		state, err := a.states.GetState(ctx, version.Namespace)
		if err != nil {
			return nil, fmt.Errorf("get state of %s: %w", version.Namespace, err)
		}
		if !state.IsInstalled() || state == domain.ArrowStateUninstalling {
			continue
		}
		parents = append(parents, version)
	}
	slices.SortStableFunc(parents, lastUsedFirst)
	return parents, nil
}

func lastUsedFirst(
	one domain.Arrow,
	other domain.Arrow,
) int {
	return other.LastUsedAt.Compare(one.LastUsedAt)
}
