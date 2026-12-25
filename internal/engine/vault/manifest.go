package vault

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/index"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

type quiverOnDisk struct {
	Collection *domain.Collection `json:"collection"`
	CachedAt   time.Time          `json:"cached_at"`
}

func getArrow(s *store, ns domain.Namespace) (ManifestFile, error) {
	mu := s.namespaceLock(string(ns))
	mu.Lock()
	defer mu.Unlock()

	meta, name, err := readCachedMeta(s, ns)
	if errors.Is(err, os.ErrNotExist) {
		return ManifestFile{}, ErrNotCached
	}
	if err != nil {
		return ManifestFile{}, err
	}

	if meta.NotFound {
		if s.clock().Sub(meta.CachedAt) > s.ttl {
			return ManifestFile{}, ErrNotCached
		}
		return ManifestFile{Commit: meta.Commit}, ErrConfirmedAbsent
	}

	content, err := os.ReadFile(filepath.Join(s.vaultPath, name+filepath.Ext(meta.Filename))) // #nosec G304 -- path derived from URL-encoded namespace
	if errors.Is(err, os.ErrNotExist) {
		return ManifestFile{}, ErrNotCached
	}
	if err != nil {
		return ManifestFile{}, err
	}

	file := ManifestFile{Content: content, Filename: meta.Filename, Ref: meta.Ref, Commit: meta.Commit, Default: meta.Default, Channels: meta.Channels, DefaultAt: meta.DefaultAt}

	if s.clock().Sub(meta.CachedAt) > s.ttl {
		return file, ErrStale
	}
	return file, nil
}

// putArrowNotFound records that ns's manifest was resolved live and
// definitively does not exist — the fetch succeeded well enough to clone
// the repository and inspect its tree, and none of the candidate filenames
// were there. Unlike putArrow, there is no manifest content to cache: only
// the meta sidecar is written, and no workdir is created, since there is
// nothing to build a workdir for. Subject to the same TTL as a positive
// entry (see getArrow), so a namespace whose ref later gains a manifest —
// possible for a branch, though not for an immutable tag — is eventually
// re-checked.
// readCachedMeta reads ns's meta under the first cache name that has one,
// and returns that name.
func readCachedMeta(s *store, ns domain.Namespace) (VaultMetadata, string, error) {
	err := os.ErrNotExist
	for _, name := range cacheNames(ns) {
		var meta VaultMetadata
		meta, err = readMeta(filepath.Join(s.vaultPath, name+metaSuffix))
		if !errors.Is(err, os.ErrNotExist) {
			return meta, name, err
		}
	}
	return VaultMetadata{}, "", err
}

func putArrowNotFound(s *store, ns domain.Namespace, commit string) error {
	mu := s.namespaceLock(string(ns))
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(s.vaultPath, 0o700); err != nil {
		return err
	}

	metaData, err := json.Marshal(VaultMetadata{
		CachedAt:  s.clock(),
		NotFound:  true,
		Namespace: ns,
		Commit:    commit,
	})
	if err != nil {
		return err
	}
	return atomicWrite(s.metaFilePath(ns), metaData)
}

func putArrow(
	s *store,
	ns domain.Namespace,
	file ManifestFile,
) error {
	if _, err := s.underNamespaces(pathsafe.Folder(ns)); err != nil {
		return err
	}
	mu := s.namespaceLock(string(ns))
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(s.vaultPath, 0o700); err != nil {
		return err
	}

	manifestPath := s.manifestFilePath(ns, file.Filename)
	if err := atomicWrite(manifestPath, file.Content); err != nil {
		return err
	}

	file, defaultAt := keepPrevious(s, ns, file)

	metaData, err := json.Marshal(VaultMetadata{
		CachedAt:  s.clock(),
		Filename:  file.Filename,
		Namespace: ns,
		Ref:       file.Ref,
		Commit:    file.Commit,
		Default:   file.Default,
		Channels:  file.Channels,
		DefaultAt: defaultAt,
	})
	if err != nil {
		return err
	}
	if err := atomicWrite(s.metaFilePath(ns), metaData); err != nil {
		return err
	}

	if file.Meta == nil {
		return nil
	}
	return s.withIndex(func(i *index.Index) error {
		return i.Upsert(ns, file.Filename, *file.Meta, s.clock(), s.indexTTL)
	})
}

// keepPrevious carries over what a write that does not set it must not drop
// from the entry it overwrites: only a refless view marks the entry it settled
// on, so a refresh, an add or an install keeps the mark and its age, and the
// channel list.
func keepPrevious(s *store, ns domain.Namespace, file ManifestFile) (ManifestFile, time.Time) {
	var defaultAt time.Time
	if file.Default {
		defaultAt = s.clock()
	}
	prev, _, err := readCachedMeta(s, ns)
	if err != nil {
		return file, defaultAt
	}
	if !file.Default && prev.Default {
		file.Default, defaultAt = true, prev.DefaultAt
	}
	if len(file.Channels) == 0 {
		file.Channels = prev.Channels
	}
	return file, defaultAt
}

func deleteArrow(s *store, ns domain.Namespace) error {
	mu := s.namespaceLock(string(ns))
	mu.Lock()
	defer mu.Unlock()

	for _, name := range cacheNames(ns) {
		if err := deleteCacheEntry(s, name); err != nil {
			return err
		}
	}
	return nil
}

func deleteCacheEntry(s *store, name string) error {
	metaPath := filepath.Join(s.vaultPath, name+metaSuffix)
	meta, err := readMeta(metaPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil // idempotent
	}
	if err != nil {
		return err
	}

	if err := os.Remove(filepath.Join(s.vaultPath, name+filepath.Ext(meta.Filename))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("vault delete: remove manifest: %w", err)
	}
	if err := os.Remove(metaPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("vault delete: remove meta: %w", err)
	}
	return nil
}

func listVersions(s *store, ns domain.Namespace) ([]string, error) {
	bare := ns.BareNamespace()

	entries, err := os.ReadDir(s.vaultPath)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return []string{}, fmt.Errorf("vault list versions: %w", err)
	}

	var versions []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), metaSuffix) {
			continue
		}

		candidate, ok := s.cachedNamespace(e.Name())
		if !ok || candidate.BareNamespace() != bare {
			continue
		}

		if ref := candidate.Ref(); ref != "" {
			versions = append(versions, ref)
		}
	}

	if versions == nil {
		return []string{}, nil
	}
	return versions, nil
}

func readMeta(path string) (VaultMetadata, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- caller validates path
	if err != nil {
		return VaultMetadata{}, err
	}
	var m VaultMetadata
	if err := json.Unmarshal(data, &m); err != nil {
		return VaultMetadata{}, err
	}
	return m, nil
}

// atomicWrite writes data to path using a temp file + rename for atomicity.
func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "*.tmp") // #nosec G304 -- dir is caller-validated
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()

	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		_ = os.Remove(tmpPath)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func acquireNamespace(s *store, ns domain.Namespace) (*sync.Mutex, string, error) {
	resolved, err := s.namespacePath(ns)
	if err != nil {
		return nil, "", err
	}
	return s.namespaceLock(ns.String()), resolved, nil
}

func getCollection(s *store, ns domain.Namespace) (*CollectionVaultEntry, string, error) {
	mu, dir, err := acquireNamespace(s, ns)
	if err != nil {
		return nil, "", err
	}
	mu.Lock()
	defer mu.Unlock()

	path := filepath.Join(dir, quiverFilename)
	data, err := os.ReadFile(path) // #nosec G304 -- path is sanitised by acquireNamespace()
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", ErrNotCached
	}
	if err != nil {
		return nil, "", err
	}

	var onDisk quiverOnDisk
	if err := json.Unmarshal(data, &onDisk); err != nil {
		return nil, "", err
	}

	entry := &CollectionVaultEntry{
		Collection: onDisk.Collection,
		Metadata:   VaultMetadata{CachedAt: onDisk.CachedAt},
	}

	if s.clock().Sub(onDisk.CachedAt) > s.ttl {
		return entry, path, ErrStale
	}
	return entry, path, nil
}

func putCollection(
	ctx context.Context,
	s *store,
	ns domain.Namespace,
	coll *domain.Collection,
) (string, error) {
	dir, err := s.claimPath(ctx, ns)
	if err != nil {
		return "", err
	}
	mu := s.namespaceLock(ns.String())
	mu.Lock()
	defer mu.Unlock()

	path := filepath.Join(dir, quiverFilename)

	onDisk := quiverOnDisk{
		Collection: coll,
		CachedAt:   s.clock(),
	}

	data, err := json.Marshal(onDisk)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	if err := atomicWrite(path, data); err != nil {
		return "", err
	}
	return path, nil
}

func deleteCollection(
	s *store,
	ns domain.Namespace,
) error {
	mu, dir, err := acquireNamespace(s, ns)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()

	quiverPath := filepath.Join(dir, quiverFilename)
	err = os.Remove(quiverPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
