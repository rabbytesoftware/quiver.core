package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type ArrowService struct {
	AddErr                 error
	UpdateResult           models.UpdateResult
	UpdateErr              error
	RemoveErr              error
	ListResult             []models.ArrowListDTO
	ListErr                error
	ListUserInstalledArg   *bool
	GetResult              *domain.Arrow
	GetErr                 error
	GetDetailResult        *models.ArrowDetailDTO
	GetDetailErr           error
	GetManifestResult      *models.ArrowManifestDTO
	GetManifestErr         error
	GetReadmeResult        string
	GetReadmeErr           error
	HasDependentsResult    bool
	HasDependentsErr       error
	GetDependentsResult    []domain.Namespace
	GetDependentsErr       error
	GetDependenciesResult  models.Plan
	GetDependenciesErr     error
	SeedErr                error
	AdoptInstalledErr      error
	ValidateManifestResult *models.ValidationResult
	ValidateManifestErr    error
	ListChannelsResult     []models.ChannelInfo
	ListChannelsErr        error
	MeasureUsageFn         func(ctx context.Context, ns domain.Namespace) (diskusage.Usage, error)
	SwitchFn               func(ctx context.Context, ns domain.Namespace, selector string, vars map[string]string) (domain.Namespace, bool, error)

	// AddCalls records the namespace each Add was called with.
	AddCalls []domain.Namespace
	// UpdateCalls records the namespace each Update was called with.
	UpdateCalls []domain.Namespace
	// AdoptInstalledCalls records the arguments each AdoptInstalled was
	// called with.
	AdoptInstalledCalls []AdoptInstalledCall
}

// AdoptInstalledCall is one recorded AdoptInstalled call.
type AdoptInstalledCall struct {
	Namespace   domain.Namespace
	ResolvedRef string
}

func (m *ArrowService) Add(
	_ context.Context,
	ns domain.Namespace,
) error {
	m.AddCalls = append(m.AddCalls, ns)
	return m.AddErr
}

func (m *ArrowService) Update(
	_ context.Context,
	ns domain.Namespace,
) (models.UpdateResult, error) {
	m.UpdateCalls = append(m.UpdateCalls, ns)
	return m.UpdateResult, m.UpdateErr
}

func (m *ArrowService) Remove(
	_ context.Context,
	_ domain.Namespace,
) error {
	return m.RemoveErr
}

func (m *ArrowService) List(
	_ context.Context,
	userInstalled *bool,
) ([]models.ArrowListDTO, error) {
	m.ListUserInstalledArg = userInstalled
	return m.ListResult, m.ListErr
}

func (m *ArrowService) Get(
	_ context.Context,
	_ domain.Namespace,
) (*domain.Arrow, error) {
	return m.GetResult, m.GetErr
}

func (m *ArrowService) GetDetail(
	_ context.Context,
	_ domain.Namespace,
) (*models.ArrowDetailDTO, error) {
	return m.GetDetailResult, m.GetDetailErr
}

func (m *ArrowService) GetManifest(
	_ context.Context,
	_ domain.Namespace,
) (*models.ArrowManifestDTO, error) {
	return m.GetManifestResult, m.GetManifestErr
}

func (m *ArrowService) GetReadme(
	_ context.Context,
	_ domain.Namespace,
) (string, error) {
	return m.GetReadmeResult, m.GetReadmeErr
}

func (m *ArrowService) HasDependents(
	_ context.Context,
	_ domain.Namespace,
	_ domain.Namespace,
) (bool, error) {
	return m.HasDependentsResult, m.HasDependentsErr
}

func (m *ArrowService) GetDependents(
	_ context.Context,
	_ domain.Namespace,
) ([]domain.Namespace, error) {
	return m.GetDependentsResult, m.GetDependentsErr
}

func (m *ArrowService) GetDependencies(
	_ context.Context,
	_ domain.Namespace,
) (models.Plan, error) {
	return m.GetDependenciesResult, m.GetDependenciesErr
}

func (m *ArrowService) AdoptInstalled(
	_ context.Context,
	ns domain.Namespace,
	resolvedRef string,
) error {
	m.AdoptInstalledCalls = append(m.AdoptInstalledCalls, AdoptInstalledCall{Namespace: ns, ResolvedRef: resolvedRef})
	return m.AdoptInstalledErr
}

func (m *ArrowService) Seed(
	_ context.Context,
	_ domain.Namespace,
	_ []byte,
) error {
	return m.SeedErr
}

func (m *ArrowService) ValidateManifest(
	_ context.Context,
	_ []byte,
) (*models.ValidationResult, error) {
	return m.ValidateManifestResult, m.ValidateManifestErr
}

func (m *ArrowService) ListChannels(
	_ context.Context,
	_ domain.Namespace,
) ([]models.ChannelInfo, error) {
	return m.ListChannelsResult, m.ListChannelsErr
}

func (m *ArrowService) MeasureUsage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	return m.MeasureUsageFn(ctx, ns)
}

func (m *ArrowService) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (row domain.Namespace, updating bool, err error) {
	return m.SwitchFn(ctx, ns, selector, vars)
}

func (m *ArrowService) Start(context.Context) {}
