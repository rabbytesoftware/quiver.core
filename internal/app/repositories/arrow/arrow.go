package arrow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	gormdb "gorm.io/gorm"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/validation"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/versioncheck"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/watch"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Arrow interface {
	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	Exists(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	GetDetail(
		ctx context.Context,
		ns domain.Namespace,
	) (*models.ArrowDetailView, error)
	GetManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ResolveManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ResolveFoundManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	Search(
		ctx context.Context,
		q models.SearchQuery,
	) ([]models.CatalogHit, error)

	Add(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
	CheckAvailable(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	TargetUnmoved(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (bool, error)
	RefreshToTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	ResolveRelease(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	Save(
		ctx context.Context,
		row domain.Arrow,
	) error
	AddDependency(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	Adopt(
		ctx context.Context,
		ns domain.Namespace,
		kind domain.SelectorKind,
		resolved domain.Resolved,
		manifest []byte,
		filename string,
	) error
	AdoptInstalled(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) error
	ValidateManifest(
		ctx context.Context,
		data []byte,
	) (*models.ValidationResult, error)
	MarkInstalled(
		ctx context.Context,
		ns domain.Namespace,
		at time.Time,
	) error
	MarkUninstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkUserInstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkLastUsed(
		ctx context.Context,
		ns domain.Namespace,
		at time.Time,
	) error
	MeasureUsage(
		ctx context.Context,
		ns domain.Namespace,
	) (diskusage.Usage, error)
	AdmitWorkDirMove(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	MoveWorkDir(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	CheckVersionNow(
		ctx context.Context,
		ns domain.Namespace,
	)
	HoldBadgeWhile(
		settling func(ns domain.Namespace) bool,
	)
	CheckInstalledVersions(
		ctx context.Context,
	)
	WatchVersions(
		ctx context.Context,
	)
	StopWatchingVersions()
	Forget(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ListChannels(
		ctx context.Context,
		ns domain.Namespace,
	) ([]models.ChannelInfo, error)
	Shutdown(
		ctx context.Context,
	) error

	OnArrowAdded(fn func(
		ctx context.Context,
		ns domain.Namespace,
		arrow domain.Arrow,
	) error) error
	OnArrowUpdated(fn func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error) error
	OnArrowRemoved(fn func(
		ctx context.Context,
		ns domain.Namespace,
	) error) error
}

type arrowService struct {
	advance.Advancer
	versioncheck.VersionCheck
	versioncheck.Badge
	arrowinternal.Hooks

	store        arrowstore.Store
	axArrow      asynx.Asynx[domain.Arrow]
	vault        vault.Vault
	manifold     manifold.Manifold
	watch        watch.Watch
	preinstalled preinstalledOpts
}

func New(
	db *gormdb.DB,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	hub apphub.WebSocketHub,
	opts ...Option,
) (Arrow, error) {
	var s *arrowService
	r, err := arrowstore.New(db, v, m, arrowstore.WithRefreshed(func(arrow domain.Arrow) {
		s.announceRefreshed(hub, arrow)
	}))
	if err != nil {
		return nil, fmt.Errorf("catalog: store: %w", err)
	}

	s = newService(r, axArrow, v, m, resolveOptions(opts))
	s.Hooks, err = arrowinternal.RegisterReactions(axArrow, r, v, hub)
	if err != nil {
		return nil, err
	}

	return s, nil
}

func newService(
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	o options,
) *arrowService {
	s := &arrowService{
		store:        r,
		axArrow:      axArrow,
		vault:        v,
		manifold:     m,
		preinstalled: o.preinstalled,
	}
	s.Badge = versioncheck.NewBadge(axArrow, o.versionOutdatedSync)
	s.Advancer = advance.New(r, axArrow, v, m, s.markIfPreinstalled, s.Sync)
	s.VersionCheck = versioncheck.New(r, axArrow, s.Advancer, s.Badge, m)
	s.watch = watch.New(watch.Interval(o.versionCheckInterval), s.CheckInstalledVersions)
	return s
}

// WithVersionCheckInterval overrides arrows.version_check_interval, the
// period of the installed rows' version check; zero turns it off.
func WithVersionCheckInterval(
	d time.Duration,
) Option {
	return func(o *options) { o.versionCheckInterval = &d }
}

func (s *arrowService) announceRefreshed(
	hub apphub.WebSocketHub,
	arrow domain.Arrow,
) {
	if hub == nil {
		return
	}
	arrow.Stars, _ = s.store.KnownStars(context.Background(), arrow.Namespace)
	hub.BroadcastArrow(apphub.ArrowEvent{Kind: apphub.CatalogUpserted, Arrow: arrow})
}

func (s *arrowService) List(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	return s.store.List(ctx, userInstalled)
}

func (s *arrowService) Get(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return s.store.Get(ctx, ns)
}

func (s *arrowService) Exists(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	return s.axArrow.Exists(ctx, ns.String())
}

func (s *arrowService) GetDetail(
	ctx context.Context,
	ns domain.Namespace,
) (*models.ArrowDetailView, error) {
	view, err := s.store.GetDetail(ctx, ns)
	if err != nil {
		return nil, err
	}
	if view != nil {
		s.CheckStale(ctx, view.Metadata, view.LastVersionCheckAt)
		s.showStars(ctx, &view.Metadata)
	}
	return view, nil
}

func (s *arrowService) showStars(
	ctx context.Context,
	arrow *domain.Arrow,
) {
	if arrow.Stars == nil {
		arrow.Stars, _ = s.store.KnownStars(ctx, arrow.Namespace)
	}
}

func (s *arrowService) MeasureUsage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	row, err := s.installedRow(ctx, ns)
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure usage: %w", err)
	}
	usage, err := s.vault.Usage(ctx, row)
	if err != nil {
		return diskusage.Usage{}, fmt.Errorf("measure usage %s: %w", row, err)
	}
	return usage, nil
}

func (s *arrowService) AdmitWorkDirMove(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	taken, err := s.vault.Usage(ctx, to)
	if err != nil || taken.Files == 0 {
		return err
	}
	moving, err := s.vault.Usage(ctx, from)
	if err != nil || moving.Files == 0 {
		return err
	}
	return fmt.Errorf("the folders of %s and %s both have files: %w", from, to, apperrors.ErrAlreadyExists)
}

func (s *arrowService) MoveWorkDir(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	err := s.vault.MoveWorkDir(ctx, from, to)
	if errors.Is(err, vault.ErrWorkDirCollision) {
		return fmt.Errorf("move work dir: %w: %w", apperrors.ErrAlreadyExists, err)
	}
	if errors.Is(err, vault.ErrWorkDirHeld) {
		return fmt.Errorf("move work dir: %w: %w", apperrors.ErrFolderInUse, err)
	}
	return err
}

func (s *arrowService) installedRow(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, err := s.store.ResolveCatalogued(ctx, ns)
	if err != nil {
		return "", err
	}
	arrow, err := s.axArrow.Get(ctx, row.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return "", fmt.Errorf("%s was forgotten: %w", row, apperrors.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", row, err)
	}
	if arrow.InstalledAt.IsZero() {
		return "", fmt.Errorf("%s is not installed: %w", row, apperrors.ErrStateViolation)
	}
	return row, nil
}

func (s *arrowService) WatchVersions(
	ctx context.Context,
) {
	s.watch.Start(ctx)
}

func (s *arrowService) StopWatchingVersions() {
	s.watch.Stop()
}

func (s *arrowService) GetManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return s.store.GetManifest(ctx, ns)
}

func (s *arrowService) ResolveManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return s.store.ResolveManifest(ctx, ns)
}

func (s *arrowService) ResolveFoundManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return s.store.ResolveFoundManifest(ctx, ns)
}

func (s *arrowService) ResolveCatalogued(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	return s.store.ResolveCatalogued(ctx, ns)
}

func (s *arrowService) Search(
	ctx context.Context,
	q models.SearchQuery,
) ([]models.CatalogHit, error) {
	return s.store.Search(ctx, q)
}

func (s *arrowService) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	exists, err := s.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	if !exists {
		return fmt.Errorf("remove: %w", apperrors.ErrNotFound)
	}

	return apperrors.FromForget(s.axArrow.Forget(ctx, ns.String()))
}

func (s *arrowService) ValidateManifest(
	ctx context.Context,
	data []byte,
) (*models.ValidationResult, error) {
	return validation.Validation(s.manifold.ParseArrow(data)), nil
}

func (s *arrowService) Forget(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return apperrors.FromForget(s.axArrow.Forget(ctx, ns.String()))
}

func (s *arrowService) Shutdown(
	ctx context.Context,
) error {
	s.stopChecks(ctx)
	s.store.Stop()
	return s.axArrow.Shutdown(ctx)
}

func (s *arrowService) stopChecks(
	ctx context.Context,
) {
	half, cancel := shutdown.Share(ctx, 2)
	defer cancel()
	s.StopChecking(half)
}
