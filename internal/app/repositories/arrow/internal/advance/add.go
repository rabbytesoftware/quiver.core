package advance

import (
	"context"
	"errors"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (a *advancer) Add(
	ctx context.Context,
	ns domain.Namespace,
) error {
	identity, arrow, err := a.store.ResolveInstall(ctx, ns, arrowstore.CacheWhenAbsent(a.identityExists))
	if err != nil {
		return fmt.Errorf("add: %w", apperrors.FromResolve(err))
	}
	arrow, err = a.fittingNew(ctx, identity, arrow)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}
	leave, err := a.door.EnterRow("add", identity, arrow)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}
	defer leave()
	arrow.UserInstalled = true
	if err := a.markIfPreinstalled(ctx, identity, arrow); err != nil {
		return err
	}
	return a.addOwned(ctx, identity, arrow)
}

func (a *advancer) fittingNew(
	ctx context.Context,
	identity domain.Namespace,
	newest *domain.Arrow,
) (*domain.Arrow, error) {
	exists, err := a.identityExists(ctx, identity)
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", identity, err)
	}
	if exists {
		return newest, nil
	}
	chosen, err := a.NewestFitting(ctx, identity, newest)
	if err != nil || chosen == newest {
		return chosen, err
	}
	return chosen, apperrors.FromResolve(a.store.CacheRelease(ctx, identity, releaseOf(chosen)))
}

func (a *advancer) addOwned(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	if err := a.ReleaseName(ctx, ns); err != nil {
		return fmt.Errorf("add: %w", err)
	}
	existing, err := a.axArrow.Get(ctx, ns.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return mapCreateErr("add", ns, a.create(ctx, ns, arrow))
	}
	if err != nil {
		return fmt.Errorf("add %s: %w", ns, err)
	}
	if existing.UserInstalled {
		return nil
	}
	_, err = a.axArrow.SendWait(ctx, arrowcmds.SetUserInstalled{Namespace: ns})
	return mapSendErr("add", ns, err)
}

func (a *advancer) AddDependency(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	identity, arrow, err := a.store.ResolveInstall(ctx, ns, arrowstore.CacheWhenAbsent(a.identityExists))
	if err != nil {
		return "", fmt.Errorf("add dependency %s: %w", ns, apperrors.FromResolve(err))
	}

	exists, err := a.axArrow.Exists(ctx, identity.String())
	if err != nil {
		return "", fmt.Errorf("add dependency %s: %w", identity, err)
	}
	if exists {
		return identity, a.useAsDependency(ctx, identity)
	}
	arrow, err = a.fittingNew(ctx, identity, arrow)
	if err != nil {
		return "", fmt.Errorf("add dependency %s: %w", identity, err)
	}
	leave, err := a.door.EnterRow("add", identity, arrow)
	if err != nil {
		return "", fmt.Errorf("add dependency %s: %w", identity, err)
	}
	defer leave()
	if err := a.ReleaseName(ctx, identity); err != nil {
		return "", fmt.Errorf("add dependency %s: %w", identity, err)
	}

	arrow.UserInstalled = false
	err = a.create(ctx, identity, arrow)
	if err != nil && !errors.Is(err, asynxModels.ErrValidation) {
		return "", mapSendErr("add dependency", identity, err)
	}
	return identity, nil
}

func (a *advancer) useAsDependency(
	ctx context.Context,
	row domain.Namespace,
) error {
	leave, err := a.door.UseName("add", row)
	if err != nil {
		return fmt.Errorf("add dependency %s: %w", row, err)
	}
	defer leave()
	if err := a.ReleaseName(ctx, row); err != nil {
		return fmt.Errorf("add dependency %s: %w", row, err)
	}
	return nil
}

func (a *advancer) identityExists(
	ctx context.Context,
	identity domain.Namespace,
) (bool, error) {
	return a.axArrow.Exists(ctx, identity.String())
}

func (a *advancer) create(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	stars, checkedAt := a.store.KnownStars(ctx, ns)
	_, err := a.axArrow.SendWait(ctx, arrowcmds.AddArrow{
		Namespace:      ns,
		ArrowMeta:      arrow.ArrowMeta,
		Variables:      arrow.Variables,
		Netbridge:      arrow.Netbridge,
		Targets:        arrow.Targets,
		Extends:        arrow.Extends,
		Extensions:     arrow.Extensions,
		Readme:         arrow.Readme,
		DirectInstall:  arrow.UserInstalled,
		SelectorKind:   arrow.SelectorKind,
		Resolved:       arrow.Resolved,
		Available:      arrow.Available,
		InstalledAt:    arrow.InstalledAt,
		AppPlaced:      arrow.AppPlaced,
		Stars:          stars,
		StarsCheckedAt: checkedAt,
	})
	return err
}

func mapCreateErr(
	op string,
	ns domain.Namespace,
	err error,
) error {
	if isRefused(err) {
		return fmt.Errorf("%s %s: %w", op, ns, apperrors.ErrAlreadyExists)
	}
	return mapSendErr(op, ns, err)
}
