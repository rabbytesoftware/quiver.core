package cataloguing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Cataloguing interface {
	Add(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Retarget(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		release models.Release,
	) error
	MarkUserInstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ReleaseName(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type cataloguing struct {
	store              arrowstore.Store
	axArrow            asynx.Asynx[domain.Arrow]
	folders            Folders
	markIfPreinstalled func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error
	knownStars func(
		ctx context.Context,
		ns domain.Namespace,
	) (*int, time.Time)
	enter func(
		op string,
		ns domain.Namespace,
	) (leave func(), err error)
}

func New(
	store arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	folders Folders,
	markIfPreinstalled func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error,
	knownStars func(
		ctx context.Context,
		ns domain.Namespace,
	) (*int, time.Time),
	enter func(
		op string,
		ns domain.Namespace,
	) (leave func(), err error),
) Cataloguing {
	return &cataloguing{
		store:              store,
		axArrow:            axArrow,
		folders:            folders,
		markIfPreinstalled: markIfPreinstalled,
		knownStars:         knownStars,
		enter:              enter,
	}
}

func (c *cataloguing) Add(
	ctx context.Context,
	ns domain.Namespace,
) error {
	identity, arrow, err := c.store.ResolveInstall(ctx, ns, arrowstore.CacheWhenAbsent(c.identityExists))
	if err != nil {
		return fmt.Errorf("add: %w", advance.MapResolveErr(err))
	}
	leave, err := c.enter("add", identity)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}
	defer leave()
	arrow.UserInstalled = true
	if err := c.markIfPreinstalled(ctx, identity, arrow); err != nil {
		return err
	}
	return c.addArrowCommand(ctx, identity, arrow)
}

func (c *cataloguing) identityExists(
	ctx context.Context,
	identity domain.Namespace,
) (bool, error) {
	return c.axArrow.Exists(ctx, identity.String())
}

func (c *cataloguing) addArrowCommand(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	if err := c.ReleaseName(ctx, ns); err != nil {
		return fmt.Errorf("add arrow: %w", err)
	}
	existing, err := c.axArrow.Get(ctx, ns.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return c.create(ctx, ns, arrow)
	}
	if err != nil {
		return fmt.Errorf("add arrow command: %w", err)
	}
	if existing.UserInstalled {
		return nil
	}
	_, err = c.axArrow.SendWait(ctx, arrowcmds.SetUserInstalled{Namespace: ns})
	return err
}

func (c *cataloguing) create(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	stars, checkedAt := c.knownStars(ctx, ns)
	_, err := c.axArrow.SendWait(ctx, arrowcmds.AddArrow{
		Namespace:      ns,
		ArrowMeta:      arrow.ArrowMeta,
		Variables:      arrow.Variables,
		Netbridge:      arrow.Netbridge,
		Targets:        arrow.Targets,
		Readme:         arrow.Readme,
		DirectInstall:  arrow.UserInstalled,
		SelectorKind:   arrow.SelectorKind,
		Resolved:       arrow.Resolved,
		Stars:          stars,
		StarsCheckedAt: checkedAt,
	})
	if err == nil {
		return nil
	}
	if isRefused(err) {
		return fmt.Errorf("add arrow: %w", apperrors.ErrAlreadyExists)
	}
	return fmt.Errorf("add arrow: %w", err)
}

func (c *cataloguing) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	exists, err := c.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	if !exists {
		return fmt.Errorf("remove: %w", apperrors.ErrNotFound)
	}
	if err := c.orderRemoval(ctx, ns); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return apperrors.FromForget(c.axArrow.Forget(ctx, ns.String()))
}

func (c *cataloguing) orderRemoval(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if c.folders == nil {
		return nil
	}
	err := c.folders.OrderRemoval(ctx, ns)
	hasNoFolder := errors.Is(err, vault.ErrInvalidNamespace)
	if err == nil || hasNoFolder {
		return nil
	}
	return fmt.Errorf("order the removal of its folder: %w: %w", apperrors.ErrWorkDirUnavailable, err)
}

func (c *cataloguing) ReleaseName(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return advance.ReleaseName(ctx, c.store.ListRepository, c.axArrow, ns)
}

func (c *cataloguing) MarkUserInstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	current, err := c.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("mark user installed %s: %w", ns, advance.MapGetErr(err))
	}
	if err := c.ReleaseName(ctx, ns); err != nil {
		return fmt.Errorf("mark user installed %s: %w", ns, err)
	}
	if current.UserInstalled {
		return nil
	}
	_, err = c.axArrow.SendWait(ctx, arrowcmds.SetUserInstalled{Namespace: ns})
	if err == nil {
		return nil
	}
	if isRefused(err) {
		return fmt.Errorf("mark user installed %s: %w", ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("mark user installed %s: %w", ns, err)
}

func isRefused(
	err error,
) bool {
	return errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed)
}
