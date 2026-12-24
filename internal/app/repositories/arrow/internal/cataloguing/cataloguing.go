package cataloguing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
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
	MarkUserInstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type cataloguing struct {
	store              arrowstore.Store
	axArrow            asynx.Asynx[domain.Arrow]
	markIfPreinstalled func(ctx context.Context, ns domain.Namespace, arrow *domain.Arrow) error
	knownStars         func(ctx context.Context, ns domain.Namespace) (*int, time.Time)
	checkFit           advance.FitCheck
}

func New(
	store arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	markIfPreinstalled func(ctx context.Context, ns domain.Namespace, arrow *domain.Arrow) error,
	knownStars func(ctx context.Context, ns domain.Namespace) (*int, time.Time),
	checkFit advance.FitCheck,
) Cataloguing {
	return &cataloguing{
		store:              store,
		axArrow:            axArrow,
		markIfPreinstalled: markIfPreinstalled,
		knownStars:         knownStars,
		checkFit:           checkFit,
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
	arrow, err = c.fitting(ctx, identity, arrow)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}
	arrow.UserInstalled = true
	if err := c.markIfPreinstalled(ctx, identity, arrow); err != nil {
		return err
	}
	return c.addArrowCommand(ctx, identity, arrow)
}

func (c *cataloguing) fitting(
	ctx context.Context,
	identity domain.Namespace,
	arrow *domain.Arrow,
) (*domain.Arrow, error) {
	exists, err := c.identityExists(ctx, identity)
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", identity, err)
	}
	if exists {
		return arrow, nil
	}
	return advance.NewestFitting(ctx, c.store, c.checkFit, identity, arrow)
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
		Extends:        arrow.Extends,
		Extensions:     arrow.Extensions,
		Readme:         arrow.Readme,
		DirectInstall:  arrow.UserInstalled,
		SelectorKind:   arrow.SelectorKind,
		Resolved:       arrow.Resolved,
		Available:      arrow.Available,
		Stars:          stars,
		StarsCheckedAt: checkedAt,
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) ||
		errors.Is(err, asynxModels.ErrPipelineFailed) {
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

	return apperrors.FromForget(c.axArrow.Forget(ctx, ns.String()))
}

func (c *cataloguing) MarkUserInstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	current, err := c.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("mark user installed %s: %w", ns, advance.MapGetErr(err))
	}
	if current.UserInstalled {
		return nil
	}
	_, err = c.axArrow.SendWait(ctx, arrowcmds.SetUserInstalled{Namespace: ns})
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) ||
		errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("mark user installed %s: %w", ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("mark user installed %s: %w", ns, err)
}
