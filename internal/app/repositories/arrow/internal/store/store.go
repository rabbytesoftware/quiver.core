package store

import (
	"context"
	"fmt"
	"sync"
	"time"

	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/catalogued"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/detail"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/listing"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/projections"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/search"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/uncatalogued"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/versionclaim"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Store interface {
	Extensions
	NewRows
	Releases
	Rows

	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	ListRepository(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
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
	KnownStars(
		ctx context.Context,
		ns domain.Namespace,
	) (stars *int, checkedAt time.Time)
	ResolveRelease(
		ctx context.Context,
		identity domain.Namespace,
		release models.Release,
	) (*domain.Arrow, error)
	ResolveInstall(
		ctx context.Context,
		ns domain.Namespace,
		opts ...InstallOption,
	) (identity domain.Namespace, arrow *domain.Arrow, err error)
	ResolveAdoption(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) (manifest.Adoption, error)
	CachedAtCommit(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, vault.ManifestFile, bool)
	KnownAbsent(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	) bool
	RecordAbsent(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	)
	CheckDrift(
		ctx context.Context,
		arrow domain.Arrow,
	) (available *domain.Available, ok bool)
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	Search(
		ctx context.Context,
		q models.SearchQuery,
	) ([]models.CatalogHit, error)

	Project(
		ctx context.Context,
		arrow domain.Arrow,
	) error
	ProjectForget(
		ctx context.Context,
		arrow domain.Arrow,
	) error

	NeedsVersionCheck(
		ctx context.Context,
		ns domain.Namespace,
		lastCheckedAt time.Time,
	) (bool, error)

	Wait()

	HeldChannels(
		ctx context.Context,
		ns domain.Namespace,
	) ([]manifold.ChannelInfo, bool)

	Stop()
}

type storeService struct {
	db           storage.Store
	projector    projections.Projector
	detail       detail.Detail
	uncatalogued uncatalogued.Uncatalogued
	versionClaim versionclaim.VersionClaim
	onRefreshed  func(domain.Arrow)
	rechecking   sync.WaitGroup
	recheckStop  context.Context
	stopRechecks context.CancelFunc
	vault        vault.Vault
	manifold     manifold.Manifold
	found        *storeService
}

func New(
	db *gormdb.DB,
	v vault.Vault,
	m manifold.Manifold,
	opts ...Option,
) (Store, error) {
	return newStore(db, v, m, time.Now, opts...)
}

// NewWithClock builds a Store whose version-check TTL gating reads the clock
// given instead of time.Now, so a test can control staleness deterministically
// without sleeping.
func NewWithClock(
	db *gormdb.DB,
	v vault.Vault,
	m manifold.Manifold,
	clock func() time.Time,
) (Store, error) {
	return newStore(db, v, m, clock)
}

func newStore(
	db *gormdb.DB,
	v vault.Vault,
	m manifold.Manifold,
	clock func() time.Time,
	opts ...Option,
) (Store, error) {
	o := resolveOptions(opts)
	st, err := storage.New(db)
	if err != nil {
		return nil, fmt.Errorf("store: storage: %w", err)
	}

	recheckStop, stopRechecks := context.WithCancel(context.Background())
	r := &storeService{
		db:           st,
		projector:    projections.New(st),
		versionClaim: versionclaim.New(st, clock),
		onRefreshed:  o.onRefreshed,
		recheckStop:  recheckStop,
		stopRechecks: stopRechecks,
		vault:        v,
		manifold:     m,
	}
	r.uncatalogued = r.newUncatalogued()
	r.detail = detail.New(st, m, r.ResolveManifest)
	r.found = r.unattended()
	return r, nil
}

func (r *storeService) newUncatalogued() uncatalogued.Uncatalogued {
	return uncatalogued.New(r.resolveRefless, newResolver(r.vault, r.manifold, r.onRefreshed), r.resolveAtTarget)
}

func (r *storeService) unattended() *storeService {
	m := r.manifold
	if m != nil {
		m = manifold.Found(m)
	}
	s := &storeService{
		db:           r.db,
		onRefreshed:  r.onRefreshed,
		recheckStop:  r.recheckStop,
		stopRechecks: r.stopRechecks,
		vault:        r.vault,
		manifold:     m,
	}
	s.uncatalogued = s.newUncatalogued()
	return s
}

func (r *storeService) Stop() {
	r.stopRechecks()
	r.Wait()
}

func (r *storeService) Wait() {
	r.rechecking.Wait()
	r.found.rechecking.Wait()
}

func (r *storeService) NeedsVersionCheck(
	ctx context.Context,
	ns domain.Namespace,
	lastCheckedAt time.Time,
) (bool, error) {
	return r.versionClaim.Claim(ctx, ns, lastCheckedAt)
}

func (r *storeService) Project(
	ctx context.Context,
	arrow domain.Arrow,
) error {
	return r.projector.Apply(ctx, arrow)
}

func (r *storeService) ProjectForget(
	ctx context.Context,
	arrow domain.Arrow,
) error {
	return r.projector.Forget(ctx, arrow)
}

func (r *storeService) List(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	return listing.Listing(ctx, r.db, userInstalled)
}

func (r *storeService) ListRows(
	ctx context.Context,
) ([]domain.Namespace, error) {
	return r.db.FindRows(ctx)
}

func (r *storeService) ListRepository(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	rows, err := r.db.FindRepository(ctx, ns.GetQUID())
	if err != nil {
		return nil, fmt.Errorf("reader list repository: %w", err)
	}
	return rows, nil
}

func (r *storeService) Get(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return catalogued.Get(ctx, r.db, ns)
}

func (r *storeService) GetDetail(
	ctx context.Context,
	ns domain.Namespace,
) (*models.ArrowDetailView, error) {
	return r.detail.Get(ctx, ns)
}

func (r *storeService) GetManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return catalogued.Manifest(ctx, r.db, ns)
}

func (r *storeService) ResolveManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	row, found, err := catalogued.Find(ctx, r.db, ns)
	if err != nil {
		return nil, fmt.Errorf("reader resolve manifest: catalog lookup: %w", err)
	}
	if found {
		return row, nil
	}
	return r.uncatalogued.Resolve(ctx, ns)
}

func (r *storeService) ResolveFoundManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return r.found.ResolveManifest(ctx, ns)
}

func (r *storeService) ResolveCatalogued(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	return catalogued.Identity(ctx, r.db, ns)
}

func (r *storeService) Search(
	ctx context.Context,
	q models.SearchQuery,
) ([]models.CatalogHit, error) {
	return search.Search(ctx, r.db, q)
}
