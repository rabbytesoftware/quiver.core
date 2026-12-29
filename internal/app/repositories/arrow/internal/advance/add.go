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
	arrow.UserInstalled = true
	if err := a.markIfPreinstalled(ctx, identity, arrow); err != nil {
		return err
	}
	return a.addOwned(ctx, identity, arrow)
}

func (a *advancer) addOwned(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	existing, err := a.axArrow.Get(ctx, ns.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return a.addNew(ctx, ns, arrow)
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

func (a *advancer) addNew(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	if err := a.requireAccepted(ctx, ns, &domain.Arrow{}, arrow, arrow.Resolved.Ref); err != nil {
		return fmt.Errorf("add %s: %w", ns, err)
	}
	return mapCreateErr("add", ns, a.create(ctx, ns, arrow))
}

func (a *advancer) ResolveRelease(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	identity, arrow, err := a.store.ResolveInstall(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("resolve release: %w", apperrors.FromResolve(err))
	}
	if err := a.requireAccepted(ctx, identity, &domain.Arrow{}, arrow, arrow.Resolved.Ref); err != nil {
		return nil, fmt.Errorf("resolve release: %w", err)
	}
	arrow.Namespace = identity
	return arrow, nil
}

func (a *advancer) Save(
	ctx context.Context,
	row domain.Arrow,
) error {
	command := a.addOf(ctx, row.Namespace, &row)
	command.LastUsedAt, command.Available, command.Replaces = row.LastUsedAt, row.Available, true
	return mapSendErr("save", row.Namespace, a.sendRetryingConflicts(ctx, command))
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
		return identity, nil
	}

	if err := a.requireAccepted(ctx, identity, &domain.Arrow{}, arrow, arrow.Resolved.Ref); err != nil {
		return "", fmt.Errorf("add dependency %s: %w", identity, err)
	}
	arrow.UserInstalled = false
	err = a.create(ctx, identity, arrow)
	if err != nil && !errors.Is(err, asynxModels.ErrValidation) {
		return "", mapSendErr("add dependency", identity, err)
	}
	return identity, nil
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
	_, err := a.axArrow.SendWait(ctx, a.addOf(ctx, ns, arrow))
	return err
}

func (a *advancer) addOf(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) arrowcmds.AddArrow {
	stars, checkedAt := a.store.KnownStars(ctx, ns)
	return arrowcmds.AddArrow{
		Namespace:      ns,
		ArrowMeta:      arrow.ArrowMeta,
		Variables:      arrow.Variables,
		Netbridge:      arrow.Netbridge,
		Targets:        arrow.Targets,
		Extending:      arrow.Extending,
		Readme:         arrow.Readme,
		DirectInstall:  arrow.UserInstalled,
		SelectorKind:   arrow.SelectorKind,
		Resolved:       arrow.Resolved,
		Stars:          stars,
		StarsCheckedAt: checkedAt,
		InstalledAt:    arrow.InstalledAt,
		Usage:          arrow.Usage,
	}
}

func mapCreateErr(
	op string,
	ns domain.Namespace,
	err error,
) error {
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("%s %s: %w", op, ns, apperrors.ErrAlreadyExists)
	}
	return mapSendErr(op, ns, err)
}
