package store

import (
	"context"
	"fmt"
	"sync"
	"time"

	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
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
	// ResolveInstall settles the identity a namespace is installed under and
	// what that identity resolves to right now: a refless namespace follows
	// its repository's default channel, any other keeps its ref as the
	// selector. The manifest is the one at the resolved commit; it is cached
	// only when CacheWhenAbsent is given and the identity has no row yet.
	ResolveInstall(
		ctx context.Context,
		ns domain.Namespace,
		opts ...InstallOption,
	) (identity domain.Namespace, arrow *domain.Arrow, err error)
	// ResolveAdoption settles the identity ns is catalogued under exactly as
	// ResolveInstall does, then resolves resolvedRef, against a live
	// snapshot, as state that identity already has installed: a ref the
	// remote does not hold is not found, and one the selector could never
	// resolve to is an invalid namespace. The manifest is the one at
	// resolvedRef's commit; nothing is cached.
	ResolveAdoption(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) (Adoption, error)
	// CachedAtCommit is the manifest the vault holds for identity at
	// target's exact commit, under the identity or at target's ref.
	CachedAtCommit(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, vault.ManifestFile, bool)
	// KnownAbsent reports whether a fetch already found no manifest at
	// target's commit: a local read, no request.
	KnownAbsent(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	) bool
	// RecordAbsent marks target's ref as holding no manifest at target's
	// commit, so a version check stops offering it.
	RecordAbsent(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	)
	// CheckDrift reports what arrow's selector points at when that differs
	// from what arrow has installed, nil when it is current. ok is false
	// whenever the remote could not answer, and the caller must then record
	// nothing. It reads the remote live, bypassing the snapshot cache: its
	// callers are already rate-limited to one check per version-check TTL.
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

	// Project makes an arrow readable. The caller decides when, because the
	// order against the reactions that run alongside it is what keeps the read
	// model honest.
	Project(
		ctx context.Context,
		arrow domain.Arrow,
	) error
	// ProjectForget is Project's mirror: it takes the arrow back out of the
	// read model.
	ProjectForget(
		ctx context.Context,
		arrow domain.Arrow,
	) error

	// NeedsVersionCheck claims the TTL slot for a passive version-drift check
	// on ns, atomically, given the last-checked timestamp the caller already
	// has in hand from the same GetDetail read. Staleness is decided in
	// memory first: only when lastCheckedAt already looks due does this fall
	// through to the atomic claim, so the overwhelming majority of calls —
	// well within the TTL — never touch the database at all. It reports false
	// with no error when there is nothing to do: no catalog row for ns, or one
	// checked more recently than the configured TTL — never an error for
	// "nothing to do".
	NeedsVersionCheck(
		ctx context.Context,
		ns domain.Namespace,
		lastCheckedAt time.Time,
	) (bool, error)

	// Wait blocks until the background rechecks started by earlier views have
	// finished, so a shutdown does not leave one writing to the vault.
	Wait()

	// HeldChannels answers ns's channel list from what the vault filed with
	// its default manifest, whatever the age, and asks the host behind it.
	HeldChannels(
		ctx context.Context,
		ns domain.Namespace,
	) ([]manifold.ChannelInfo, bool)

	// Stop cancels the background rechecks and waits for them, so a shutdown
	// neither lingers on a slow git host nor leaves one writing to the vault.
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
