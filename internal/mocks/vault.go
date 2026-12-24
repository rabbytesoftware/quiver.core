package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Vault struct {
	GetArrowFile  vault.ManifestFile
	GetArrowErr   error
	PutArrowErr   error
	PutArrowCalls int
	PutArrowFiles []vault.ManifestFile
	ArrowOps      []string

	PutArrowNotFoundErr        error
	PutArrowNotFoundCalls      int
	PutArrowNotFoundNamespaces []domain.Namespace
	PutArrowNotFoundCommits    []string

	OrderRemovalErr  error
	DeleteArrowErr   error
	DeleteArrowCalls int
	ListVersionsResp []string
	ListVersionsErr  error

	WorkDirValue      string
	WorkDirErr        error
	WorkDirNamespaces []domain.Namespace

	GetCollectionEntry  *vault.CollectionVaultEntry
	GetCollectionPath   string
	GetCollectionErr    error
	PutCollectionPath   string
	PutCollectionErr    error
	PutCollectionCalls  int
	DeleteCollectionErr error

	ListCachedCollectionsResult []domain.Namespace
	ListCachedCollectionsErr    error
	ListCachedCollectionsCalls  int

	SearchArrowsResult []vault.IndexRow
	SearchArrowsErr    error
	SearchArrowsQuery  vault.IndexQuery
	FindStarsResult    *int
	FindStarsErr       error
	UsageResult        diskusage.Usage
	UsageErr           error
	ForgetArrowErr     error
	ForgetArrowCalls   int

	CloseErr   error
	CloseCalls int
}

func (m *Vault) GetArrow(
	_ context.Context,
	_ domain.Namespace,
) (vault.ManifestFile, error) {
	return m.GetArrowFile, m.GetArrowErr
}

func (m *Vault) PutArrow(
	_ context.Context,
	ns domain.Namespace,
	file vault.ManifestFile,
) error {
	m.PutArrowCalls++
	m.ArrowOps = append(m.ArrowOps, "put "+ns.String())
	m.PutArrowFiles = append(m.PutArrowFiles, file)
	return m.PutArrowErr
}

func (m *Vault) PutArrowNotFound(
	_ context.Context,
	ns domain.Namespace,
	commit string,
) error {
	m.PutArrowNotFoundCalls++
	m.PutArrowNotFoundNamespaces = append(m.PutArrowNotFoundNamespaces, ns)
	m.PutArrowNotFoundCommits = append(m.PutArrowNotFoundCommits, commit)
	return m.PutArrowNotFoundErr
}

func (m *Vault) DeleteArrow(
	_ context.Context,
	ns domain.Namespace,
) error {
	m.DeleteArrowCalls++
	m.ArrowOps = append(m.ArrowOps, "delete "+ns.String())
	return m.DeleteArrowErr
}

func (m *Vault) ListVersions(
	_ context.Context,
	_ domain.Namespace,
) ([]string, error) {
	return m.ListVersionsResp, m.ListVersionsErr
}

func (m *Vault) WorkDir(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	m.WorkDirNamespaces = append(m.WorkDirNamespaces, ns)
	return m.WorkDirValue, m.WorkDirErr
}

func (m *Vault) OrderRemoval(
	_ context.Context,
	_ domain.Namespace,
) error {
	return m.OrderRemovalErr
}

func (m *Vault) WorkDirPath(
	_ context.Context,
	_ domain.Namespace,
) (string, error) {
	return m.WorkDirValue, m.WorkDirErr
}

func (m *Vault) FindWorkDir(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	return m.WorkDir(ctx, ns)
}

func (m *Vault) DeleteWorkDir(
	_ context.Context,
	_ domain.Namespace,
	_ func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	return nil
}

func (m *Vault) KeepFolders(
	_ context.Context,
	_ []domain.Namespace,
	_ []domain.Namespace,
) error {
	return nil
}

func (m *Vault) FinishRemovals(
	_ context.Context,
	_ []domain.Namespace,
) error {
	return nil
}

func (m *Vault) MovedFolders() (map[domain.Namespace]domain.Namespace, error) {
	return nil, nil
}

func (m *Vault) Rehome(
	_ context.Context,
	_ domain.Namespace,
	_ domain.Namespace,
	_ func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	return nil
}

func (m *Vault) GetCollection(
	_ context.Context,
	_ domain.Namespace,
) (*vault.CollectionVaultEntry, string, error) {
	return m.GetCollectionEntry, m.GetCollectionPath, m.GetCollectionErr
}

func (m *Vault) PutCollection(
	_ context.Context,
	_ domain.Namespace,
	_ *domain.Collection,
) (string, error) {
	m.PutCollectionCalls++
	return m.PutCollectionPath, m.PutCollectionErr
}

func (m *Vault) ListCachedCollections(_ context.Context) ([]domain.Namespace, error) {
	m.ListCachedCollectionsCalls++
	return m.ListCachedCollectionsResult, m.ListCachedCollectionsErr
}

func (m *Vault) DeleteCollection(
	_ context.Context,
	_ domain.Namespace,
) error {
	return m.DeleteCollectionErr
}

func (m *Vault) SearchArrows(
	_ context.Context,
	q vault.IndexQuery,
) ([]vault.IndexRow, error) {
	m.SearchArrowsQuery = q
	return m.SearchArrowsResult, m.SearchArrowsErr
}

func (m *Vault) FindStars(
	_ context.Context,
	_ domain.Namespace,
) (*int, error) {
	return m.FindStarsResult, m.FindStarsErr
}

func (m *Vault) Usage(
	_ context.Context,
	_ domain.Namespace,
) (diskusage.Usage, error) {
	return m.UsageResult, m.UsageErr
}

func (m *Vault) ForgetArrow(
	_ context.Context,
	_ domain.Namespace,
) error {
	m.ForgetArrowCalls++
	return m.ForgetArrowErr
}

func (m *Vault) Start(_ context.Context) {}

func (m *Vault) Close() error {
	m.CloseCalls++
	return m.CloseErr
}
