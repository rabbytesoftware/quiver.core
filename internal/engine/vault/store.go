package vault

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/footprint"
)

const (
	defaultTTL      = 24 * time.Hour
	defaultIndexTTL = 720 * time.Hour
	indexFilename   = "index.db"
)

type store struct {
	vaultPath      string
	namespacesPath string
	ttl            time.Duration
	indexTTL       time.Duration
	sweepInterval  time.Duration
	clock          func() time.Time
	idx            *index
	idxMu          sync.Mutex
	closed         bool
	mu             sync.RWMutex
	locks          map[string]*sync.Mutex
	movedOut       []MovedOut
}

func New(
	vaultPath string,
	namespacesPath string,
	ttl time.Duration,
	movedOut ...MovedOut,
) (Vault, error) {
	if vaultPath == "" {
		vaultPath = metadata.GetVaultPath()
	}
	if namespacesPath == "" {
		namespacesPath = metadata.GetNamespacesPath()
	}
	if ttl == 0 {
		ttl = defaultTTL
		if d, err := time.ParseDuration(config.GetVault().TTL); err == nil && d > 0 {
			ttl = d
		}
	}
	sweepInterval := 5 * time.Minute
	if d, err := time.ParseDuration(config.GetVault().SweepInterval); err == nil && d > 0 {
		sweepInterval = d
	}
	return newStore(vaultPath, namespacesPath, ttl, sweepInterval, time.Now, movedOut...)
}

func NewWithClock(
	vaultPath string,
	namespacesPath string,
	ttl time.Duration,
	clock func() time.Time,
) (Vault, error) {
	return newStore(vaultPath, namespacesPath, ttl, 5*time.Minute, clock)
}

func newStore(
	vaultPath string,
	namespacesPath string,
	ttl time.Duration,
	sweepInterval time.Duration,
	clock func() time.Time,
	movedOut ...MovedOut,
) (Vault, error) {
	if err := os.MkdirAll(vaultPath, 0o700); err != nil {
		return nil, fmt.Errorf("vault: create dir: %w", err)
	}

	idx, err := openIndex(filepath.Join(vaultPath, indexFilename))
	if err != nil {
		return nil, fmt.Errorf("vault: %w", err)
	}

	return &store{
		vaultPath:      vaultPath,
		namespacesPath: namespacesPath,
		ttl:            ttl,
		indexTTL:       resolveIndexTTL(),
		sweepInterval:  sweepInterval,
		clock:          clock,
		idx:            idx,
		locks:          make(map[string]*sync.Mutex),
		movedOut:       movedOut,
	}, nil
}

func resolveIndexTTL() time.Duration {
	ttl := defaultIndexTTL
	if d, err := time.ParseDuration(config.GetVault().IndexTTL); err == nil && d > 0 {
		ttl = d
	}
	return ttl
}

func (s *store) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(s.sweepInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.sweep()
			}
		}
	}()
}

// Close releases the index database. It is idempotent: the daemon closes the
// vault once, but a constructor that failed downstream discards it too, and the
// two must be able to overlap without double-closing a handle.
//
// The sweep goroutine is not stopped here — it exits with the context Start was
// given, which the daemon cancels before shutting anything down. A sweep that
// lands afterwards finds the index closed and leaves it alone.
func (s *store) Close() error {
	s.idxMu.Lock()
	defer s.idxMu.Unlock()

	if s.closed {
		return nil
	}
	s.closed = true
	return s.idx.close()
}

// withIndex runs fn under the lifecycle lock, so Close can never land while a
// connection is checked out and an in-flight query can never be handed a handle
// that is already gone. A closed vault reports ErrClosed rather than driving a
// dead database.
func (s *store) withIndex(fn func(i *index) error) error {
	s.idxMu.Lock()
	defer s.idxMu.Unlock()

	if s.closed {
		return ErrClosed
	}
	return fn(s.idx)
}

// namespaceLock returns the per-namespace mutex, creating it on first access.
func (s *store) namespaceLock(key string) *sync.Mutex {
	s.mu.RLock()
	if m, ok := s.locks[key]; ok {
		s.mu.RUnlock()
		return m
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.locks[key]; ok {
		return m
	}
	m := &sync.Mutex{}
	s.locks[key] = m
	return m
}

const metaSuffix = ".meta.json"

func (s *store) metaFilePath(ns domain.Namespace) string {
	return filepath.Join(s.vaultPath, encodeNS(ns)+metaSuffix)
}

func (s *store) manifestFilePath(ns domain.Namespace, filename string) string {
	return filepath.Join(s.vaultPath, encodeNS(ns)+filepath.Ext(filename))
}

// cacheNames lists the names ns's manifest cache has had, current first: an
// entry an earlier layout wrote is still read, and deleted with the rest.
func cacheNames(ns domain.Namespace) []string {
	current, legacy := encodeNS(ns), legacyEncodeNS(ns)
	if current == legacy || len(legacy+metaSuffix) > maxComponentLen {
		return []string{current}
	}
	return []string{current, legacy}
}

// cachedNamespace reads the namespace a cache entry belongs to from its
// meta file name, or from the meta itself when the name was capped.
func (s *store) cachedNamespace(metaName string) (domain.Namespace, bool) {
	encoded := strings.TrimSuffix(metaName, metaSuffix)
	if isHashed(encoded) {
		meta, err := readMeta(filepath.Join(s.vaultPath, metaName))
		return meta.Namespace, err == nil && meta.Namespace != ""
	}
	decoded, err := url.PathUnescape(encoded)
	return domain.Namespace(decoded), err == nil
}

func (s *store) WorkDir(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	if err := ns.Validate(); err != nil {
		return "", ErrInvalidNamespace
	}
	dir, err := s.namespacePath(ns)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("workdir %s: %w", ns, err)
	}
	return dir, nil
}

func (s *store) Usage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	if err := ns.Validate(); err != nil {
		return diskusage.Usage{}, ErrInvalidNamespace
	}
	dir, err := s.namespacePath(ns)
	if err != nil {
		return diskusage.Usage{}, err
	}
	usage := diskusage.Usage{MeasuredAt: s.clock().UTC()}
	folders := []string{dir}
	for _, movedOut := range s.movedOut {
		moved, err := movedOut(ctx, dir)
		if err != nil {
			return diskusage.Usage{}, fmt.Errorf("usage %s: %w", ns, err)
		}
		folders = append(folders, moved...)
	}
	for _, folder := range folders {
		bytes, files, err := footprint.Count(ctx, folder)
		if err != nil {
			return diskusage.Usage{}, fmt.Errorf("usage %s: %w", ns, err)
		}
		usage.Bytes += bytes
		usage.Files += files
	}
	return usage, nil
}

func (s *store) GetArrow(
	ctx context.Context,
	ns domain.Namespace,
) (ManifestFile, error) {
	if err := ns.Validate(); err != nil {
		return ManifestFile{}, ErrInvalidNamespace
	}
	return getArrow(s, ns)
}

func (s *store) GetCollection(
	ctx context.Context,
	ns domain.Namespace,
) (*CollectionVaultEntry, string, error) {
	if err := ns.Validate(); err != nil {
		return nil, "", ErrInvalidNamespace
	}
	return getCollection(s, ns)
}

func (s *store) PutArrow(
	ctx context.Context,
	ns domain.Namespace,
	file ManifestFile,
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	return putArrow(s, ns, file)
}

func (s *store) PutArrowNotFound(
	ctx context.Context,
	ns domain.Namespace,
	commit string,
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	return putArrowNotFound(s, ns, commit)
}

func (s *store) PutCollection(
	ctx context.Context,
	ns domain.Namespace,
	quiver *domain.Collection,
) (string, error) {
	if err := ns.Validate(); err != nil {
		return "", ErrInvalidNamespace
	}
	return putCollection(s, ns, quiver)
}

func (s *store) ListCachedCollections(_ context.Context) ([]domain.Namespace, error) {
	return listCachedQuivers(s)
}

func (s *store) DeleteArrow(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	return deleteArrow(s, ns)
}

func (s *store) DeleteWorkDir(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	dir, err := s.namespacePath(ns)
	if errors.Is(err, ErrWorkDirCollision) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("workdir delete %s: %w", ns, err)
	}
	s.pruneParents(dir)
	return nil
}

func (s *store) pruneParents(
	dir string,
) {
	for parent := filepath.Dir(dir); parent != s.namespacesPath; parent = filepath.Dir(parent) {
		removeMacOSMetadata(parent)
		entries, err := os.ReadDir(parent)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(parent); err != nil {
			return
		}
	}
}

func (s *store) MoveWorkDir(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if from.Validate() != nil || to.Validate() != nil {
		return ErrInvalidNamespace
	}
	source, err := s.namespacePath(from)
	if errors.Is(err, ErrWorkDirCollision) || from == to {
		return nil
	}
	if err != nil {
		return err
	}
	target, err := s.namespacePath(to)
	if err != nil {
		return err
	}
	_, moving, err := footprint.Count(ctx, source)
	if err != nil || moving == 0 {
		return err
	}
	if _, taken, err := footprint.Count(ctx, target); err != nil || taken > 0 {
		return errors.Join(ErrWorkDirCollision, err)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("workdir move %s: %w", to, err)
	}
	if err := os.Rename(source, target); err != nil {
		return fmt.Errorf("workdir move %s: %w: %w", from, ErrWorkDirHeld, err)
	}
	s.pruneParents(source)
	return nil
}

func (s *store) DeleteCollection(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	return deleteCollection(s, ns)
}

func (s *store) ListVersions(
	ctx context.Context,
	ns domain.Namespace,
) ([]string, error) {
	if err := ns.BareNamespace().Validate(); err != nil {
		return []string{}, nil
	}
	return listVersions(s, ns)
}

func (s *store) SearchArrows(
	_ context.Context,
	q IndexQuery,
) ([]IndexRow, error) {
	var rows []IndexRow
	err := s.withIndex(func(i *index) error {
		var searchErr error
		rows, searchErr = i.search(q, s.clock())
		return searchErr
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *store) FindStars(
	_ context.Context,
	ns domain.Namespace,
) (stars *int, err error) {
	err = s.withIndex(func(i *index) error {
		stars, err = i.findStars(ns, s.clock())
		return err
	})
	return stars, err
}

func (s *store) ForgetArrow(
	_ context.Context,
	ns domain.Namespace,
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	return s.withIndex(func(i *index) error { return i.forget(ns) })
}

// removeMacOSMetadata deletes Finder-created metadata files (.DS_Store, ._*)
// from dir so they don't block empty-directory detection during pruning.
func removeMacOSMetadata(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if name == ".DS_Store" || (len(name) > 2 && name[:2] == "._") {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}
