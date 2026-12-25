package keeping

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping struct {
	Sources

	platform domain.OS
	leaving  sync.Mutex
}

func New(
	sources Sources,
	platform domain.OS,
) *Keeping {
	return &Keeping{Sources: sources, platform: platform}
}

func (k *Keeping) MarkParent(
	ctx context.Context,
	extension domain.Namespace,
) error {
	parent, linked, err := k.Kinship.ParentOf(ctx, extension)
	if err != nil || !linked {
		return err
	}
	if err := k.Marker.MarkUserInstalled(ctx, parent); err != nil {
		return fmt.Errorf("mark %s as wanted: %w", parent, err)
	}
	return nil
}

func (k *Keeping) IsNeeded(
	ctx context.Context,
	arrow domain.Arrow,
	leaving domain.Namespace,
) (bool, error) {
	naming, err := k.naming(ctx, arrow)
	if err != nil {
		return false, err
	}
	if k.isAnyHere(ctx, naming, leaving) {
		return true, nil
	}
	kept, err := k.isKept(ctx, arrow.Namespace, leaving)
	if err != nil || kept {
		return kept, err
	}
	return k.isWanted(ctx, arrow)
}

func (k *Keeping) HasInstalledDependent(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	naming, err := k.naming(ctx, domain.Arrow{Namespace: ns})
	return err == nil && k.isAnyHere(ctx, naming, ns), err
}

func (k *Keeping) naming(
	ctx context.Context,
	arrow domain.Arrow,
) (naming []domain.Namespace, err error) {
	arrows, err := k.Library.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("who needs %s: %w", arrow.Namespace, err)
	}
	versions := models.VersionsOf(arrows)
	for _, version := range versions {
		if !names(version.Targets[k.platform], arrow, versions) {
			continue
		}
		naming = append(naming, version.Namespace)
	}
	return naming, nil
}

func names(
	target domain.Target,
	arrow domain.Arrow,
	versions []domain.Arrow,
) bool {
	if !arrow.Brought {
		return target.Allows(arrow.Namespace)
	}
	return slices.Contains(target.StandsFor(versions), arrow.Namespace)
}

func (k *Keeping) isAnyHere(
	ctx context.Context,
	arrows []domain.Namespace,
	leaving domain.Namespace,
) bool {
	return slices.ContainsFunc(arrows, func(ns domain.Namespace) bool { return ns != leaving && k.isHere(ctx, ns) })
}

func (k *Keeping) isHere(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	state, err := k.States.GetState(ctx, ns)
	isGone := state == "" || state == domain.ArrowStateAbsent || state == domain.ArrowStateRemoved
	return err != nil || !isGone
}

func (k *Keeping) isWanted(
	ctx context.Context,
	arrow domain.Arrow,
) (bool, error) {
	if arrow.UserInstalled {
		return true, nil
	}
	needed, err := k.NeedsParent(ctx, arrow.Namespace)
	if err != nil {
		return false, fmt.Errorf("which extensions need %s: %w", arrow.Namespace, err)
	}
	return needed, nil
}

func (k *Keeping) NeedsParent(
	ctx context.Context,
	parent domain.Namespace,
) (bool, error) {
	linked, err := k.Kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return false, err
	}
	for _, extension := range linked {
		needs, err := k.isHereOrComing(ctx, extension)
		if err != nil || needs {
			return needs, err
		}
	}
	return false, nil
}

func (k *Keeping) isHereOrComing(
	ctx context.Context,
	extension domain.Namespace,
) (bool, error) {
	state, err := k.States.GetState(ctx, extension)
	if err != nil {
		return false, fmt.Errorf("get state of %s: %w", extension, err)
	}
	if state.StaysInstalled() {
		return true, nil
	}
	return k.HasJob(ctx, extension)
}
