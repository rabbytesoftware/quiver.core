package arrow

import (
	"context"
	"fmt"
	"time"

	"github.com/char2cs/asynx"
	gormdb "gorm.io/gorm"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	arrowinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/cataloguing"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/door"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/measuring"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/starcheck"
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
	ListRows(
		ctx context.Context,
	) ([]domain.Namespace, error)
	ListRepository(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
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
	Retarget(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		release models.Release,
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
	FetchTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
		known *manifest.Fetched,
	) (manifest.Fetched, error)
	FetchVersion(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	InstalledManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	StageTarget(
		ctx context.Context,
		ns domain.Namespace,
		target manifest.Fetched,
	) (*domain.Arrow, error)
	AddDependency(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	Adopt(
		ctx context.Context,
		ns domain.Namespace,
		kind domain.SelectorKind,
		resolved domain.Resolved,
		raw []byte,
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
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
	CheckVersionNow(
		ctx context.Context,
		ns domain.Namespace,
	)
	HoldBadgeWhile(
		settling func(ns domain.Namespace) bool,
	)
	GuardNames(
		enter door.EnterFn,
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
	OnArrowAdded(
		fn func(
			ctx context.Context,
			ns domain.Namespace,
			arrow domain.Arrow,
		) error,
	) error
	OnArrowUpdated(
		fn func(
			ctx context.Context,
			ns domain.Namespace,
			arrow *domain.Arrow,
		) error,
	) error
	OnArrowRemoved(
		fn func(
			ctx context.Context,
			ns domain.Namespace,
		) error,
	) error
}

type arrowService struct {
	advance.Advancer
	cataloguing.Cataloguing
	versioncheck.VersionCheck
	versioncheck.Badge
	starcheck.StarCheck
	measuring.Measuring
	door.Door
	arrowinternal.Hooks

	store        arrowstore.Store
	axArrow      asynx.Asynx[domain.Arrow]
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
		manifold:     m,
		preinstalled: o.preinstalled,
		Door:         door.New(),
	}
	s.Badge = versioncheck.NewBadge(axArrow, o.versionOutdatedSync)
	s.Advancer = advance.New(r, axArrow, v, m, s.Sync, s.Enter)
	s.VersionCheck = versioncheck.New(r, axArrow, s.Advancer, s.Badge)
	s.StarCheck = starcheck.New(r, axArrow, v, m, time.Now)
	s.Measuring = measuring.New(r, axArrow, v)
	s.Cataloguing = cataloguing.New(r, axArrow, v, s.markIfPreinstalled, s.KnownStars, s.Enter)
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
	arrow.Stars, _ = s.KnownStars(context.Background(), arrow.Namespace)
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
	s.CheckStars(ctx, *arrow)
	if arrow.Stars == nil {
		arrow.Stars, _ = s.KnownStars(ctx, arrow.Namespace)
	}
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

func (s *arrowService) ListRows(
	ctx context.Context,
) ([]domain.Namespace, error) {
	return s.store.ListRows(ctx)
}

func (s *arrowService) ListRepository(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return s.store.ListRepository(ctx, ns)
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

func (s *arrowService) ValidateManifest(
	ctx context.Context,
	data []byte,
) (*models.ValidationResult, error) {
	return validation.Validation(s.manifold.ParseArrow(data)), nil
}

// MarkInstalled stays on Send. It is called from inside a runtime projection,
// and waiting there would close the circular wait newAsynx documents
// (internal/app/container.go): an arrow worker blocked on axRuntime for the
// forget cascade while a runtime worker blocks on axArrow for this. Nothing
// reads the install stamp before the runtime reports the arrow ready anyway.
func (s *arrowService) MarkInstalled(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	_, err := s.axArrow.Send(ctx, arrowcmds.MarkInstalled{
		Namespace:   ns,
		InstalledAt: at,
	})
	return err
}

// MarkUninstalled stays on Send for the same reason MarkInstalled does: it is
// sent from the same runtime projection, so waiting here would close the same
// circular wait.
func (s *arrowService) MarkUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	_, err := s.axArrow.Send(ctx, arrowcmds.MarkUninstalled{Namespace: ns})
	return err
}

// MarkLastUsed stays on Send for the same reason MarkInstalled does: it is
// sent from the same runtime projection, so waiting here would close the same
// circular wait.
func (s *arrowService) MarkLastUsed(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	_, err := s.axArrow.Send(ctx, arrowcmds.MarkLastUsed{
		Namespace:  ns,
		LastUsedAt: at,
	})
	return err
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
	s.StopCheckingStars(half)
	s.StopMeasuring(half)
}

func (s *arrowService) ListChannels(
	ctx context.Context,
	ns domain.Namespace,
) ([]models.ChannelInfo, error) {
	channels, held := s.store.HeldChannels(ctx, ns)
	var err error
	if !held {
		channels, err = s.manifold.ListChannels(ctx, ns)
	}
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	out := make([]models.ChannelInfo, 0, len(channels))
	for _, c := range channels {
		out = append(out, models.ChannelInfo{
			Name:    c.Name,
			Kind:    c.Kind,
			Latest:  c.Latest,
			Count:   c.Count,
			Members: c.Members,
		})
	}
	return out, nil
}
