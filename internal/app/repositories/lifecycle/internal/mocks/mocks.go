package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type MockArrow struct {
	MockSwitchedArrow

	ListRowsFn func(
		ctx context.Context,
	) ([]domain.Namespace, error)
	ListFn func(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	ListRepositoryFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
	ResolveCataloguedFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	GetFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ExistsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	CheckAvailableFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	TargetUnmovedFn func(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (bool, error)
	ResolveManifestFn func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error)
	RefreshToTargetFn func(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	FetchTargetFn func(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
		known *manifest.Fetched,
	) (manifest.Fetched, error)
	InstalledManifestFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	StageTargetFn func(
		ctx context.Context,
		ns domain.Namespace,
		target manifest.Fetched,
	) (*domain.Arrow, error)
	AddDependencyFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	RemoveFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkUserInstalledFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	AdvanceFn func(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
}

func (m *MockArrow) List(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx, userInstalled)
	}
	return []models.ArrowView{}, nil
}

func (m *MockArrow) ResolveCatalogued(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	if m.ResolveCataloguedFn != nil {
		return m.ResolveCataloguedFn(ctx, ns)
	}
	return ns, nil
}

func (m *MockArrow) Get(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, ns)
	}
	return &domain.Arrow{Namespace: ns}, nil
}

func (m *MockArrow) ListRepository(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	if m.ListRepositoryFn != nil {
		return m.ListRepositoryFn(ctx, ns)
	}
	return []domain.Arrow{}, nil
}

func (m *MockArrow) Exists(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	if m.ExistsFn != nil {
		return m.ExistsFn(ctx, ns)
	}
	return false, nil
}

func (m *MockArrow) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.RemoveFn != nil {
		return m.RemoveFn(ctx, ns)
	}
	return nil
}

func (m *MockArrow) CheckAvailable(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Available, error) {
	if m.CheckAvailableFn != nil {
		return m.CheckAvailableFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockArrow) TargetUnmoved(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (bool, error) {
	if m.TargetUnmovedFn != nil {
		return m.TargetUnmovedFn(ctx, ns, target)
	}
	return true, nil
}

func (m *MockArrow) ResolveManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if m.ResolveManifestFn != nil {
		return m.ResolveManifestFn(ctx, ns)
	}
	return &domain.Arrow{Namespace: ns}, nil
}

func (m *MockArrow) RefreshToTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (*domain.Arrow, error) {
	if m.RefreshToTargetFn != nil {
		return m.RefreshToTargetFn(ctx, ns, target)
	}
	return &domain.Arrow{Namespace: ns}, nil
}

func (m *MockArrow) FetchTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
	known *manifest.Fetched,
) (manifest.Fetched, error) {
	if m.FetchTargetFn != nil {
		return m.FetchTargetFn(ctx, ns, target, known)
	}
	return manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns}, Release: target}, nil
}

func (m *MockArrow) InstalledManifest(
	ctx context.Context,
	ns domain.Namespace,
) (manifest.Fetched, error) {
	if m.InstalledManifestFn != nil {
		return m.InstalledManifestFn(ctx, ns)
	}
	return manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns}}, nil
}

func (m *MockArrow) StageTarget(
	ctx context.Context,
	ns domain.Namespace,
	target manifest.Fetched,
) (*domain.Arrow, error) {
	if m.StageTargetFn != nil {
		return m.StageTargetFn(ctx, ns, target)
	}
	return target.Arrow, nil
}

func (m *MockArrow) AddDependency(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	if m.AddDependencyFn != nil {
		return m.AddDependencyFn(ctx, ns)
	}
	return ns, nil
}

func (m *MockArrow) MarkUserInstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.MarkUserInstalledFn != nil {
		return m.MarkUserInstalledFn(ctx, ns)
	}
	return nil
}

func (m *MockArrow) Advance(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) error {
	if m.AdvanceFn != nil {
		return m.AdvanceFn(ctx, ns, target)
	}
	return nil
}

type MockRuntime struct {
	MockSwitchedRuntime

	PrepareFn        func(ctx context.Context, order domainRuntime.RunOrder) error
	BeginInstallFn   func(ctx context.Context, order domainRuntime.RunOrder) error
	BeginExecutionFn func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	BeginStopFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginUninstallFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	BeginUpdateFn    func(ctx context.Context, order domainRuntime.RunOrder) error
	OnRuntimeEndedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	GetStateFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	LookForAppsFn func(
		ctx context.Context,
	)
	GetRuntimeFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	ListenEndedFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error)
	MarkOutdatedFn func(
		ctx context.Context,
		ns domain.Namespace,
		addedDeps []domain.Namespace,
		removedDeps []domain.Namespace,
	) error
	SettleDepSyncFn func(
		ctx context.Context,
		ns domain.Namespace,
		pending domainRuntime.DepSyncInfo,
	) error
	ReconcileVersionBadgeFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ForgetFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	AwaitStoppedFn      func(ctx context.Context, ns domain.Namespace) error
	SettlePortsFn       func(ctx context.Context, ns domain.Namespace) error
	CheckExecutionFn    func(ctx context.Context, ns domain.Namespace, method string, vars map[string]string) error
	BeginServiceFn      func(ctx context.Context, ns domain.Namespace) error
	ServiceRunsFn       func(ctx context.Context) ([]domain.Namespace, error)
	MethodsFn           func(arrow domain.Arrow) []domain.MethodEntry
	ForgottenNamespaces []domain.Namespace
	ForgetErr           error
}

func (m *MockRuntime) Prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if m.PrepareFn != nil {
		return m.PrepareFn(ctx, order)
	}
	return nil
}

func (m *MockRuntime) Fetch(
	context.Context,
	domainRuntime.RunOrder,
	func(progress downloadjob.Progress),
) error {
	return nil
}

func (m *MockRuntime) FetchSize(
	context.Context,
	domainRuntime.RunOrder,
) (downloadjob.Size, error) {
	return downloadjob.Size{}, nil
}

func (m *MockRuntime) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if m.BeginInstallFn != nil {
		return m.BeginInstallFn(ctx, order)
	}
	return nil
}

func (m *MockRuntime) BeginExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if m.BeginExecutionFn != nil {
		return m.BeginExecutionFn(ctx, ns, method, vars)
	}
	return nil
}

func (m *MockRuntime) BeginStop(ctx context.Context, ns domain.Namespace) error {
	if m.BeginStopFn != nil {
		return m.BeginStopFn(ctx, ns)
	}
	return nil
}

func (m *MockRuntime) BeginUninstall(ctx context.Context, ns domain.Namespace, vars map[string]string) error {
	if m.BeginUninstallFn != nil {
		return m.BeginUninstallFn(ctx, ns, vars)
	}
	return nil
}

func (m *MockRuntime) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if m.BeginUpdateFn != nil {
		return m.BeginUpdateFn(ctx, order)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeEnded(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) error {
	if m.OnRuntimeEndedFn != nil {
		return m.OnRuntimeEndedFn(fn)
	}
	return nil
}

func (m *MockRuntime) GetState(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	if m.GetStateFn != nil {
		return m.GetStateFn(ctx, ns)
	}
	return domain.ArrowStateAbsent, nil
}

func (m *MockRuntime) LookForApps(
	ctx context.Context,
) {
	if m.LookForAppsFn != nil {
		m.LookForAppsFn(ctx)
	}
}

func (m *MockRuntime) GetRuntime(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	if m.GetRuntimeFn != nil {
		return m.GetRuntimeFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockRuntime) ListenEnded(
	ctx context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	if m.ListenEndedFn != nil {
		return m.ListenEndedFn(ctx, ns)
	}
	ch := make(chan domainRuntime.ArrowRuntime, 1)
	ch <- domainRuntime.ArrowRuntime{Ref: ns}
	return ch, func() {}, nil
}

func (m *MockRuntime) MarkOutdated(
	ctx context.Context,
	ns domain.Namespace,
	addedDeps []domain.Namespace,
	removedDeps []domain.Namespace,
) error {
	if m.MarkOutdatedFn != nil {
		return m.MarkOutdatedFn(ctx, ns, addedDeps, removedDeps)
	}
	return nil
}

func (m *MockRuntime) SettleDepSync(
	ctx context.Context,
	ns domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) error {
	if m.SettleDepSyncFn != nil {
		return m.SettleDepSyncFn(ctx, ns, pending)
	}
	return nil
}

func (m *MockRuntime) ReconcileVersionBadge(ctx context.Context, ns domain.Namespace) error {
	if m.ReconcileVersionBadgeFn != nil {
		return m.ReconcileVersionBadgeFn(ctx, ns)
	}
	return nil
}

func (m *MockRuntime) Forget(ctx context.Context, ns domain.Namespace) error {
	m.ForgottenNamespaces = append(m.ForgottenNamespaces, ns)
	if m.ForgetFn != nil {
		return m.ForgetFn(ctx, ns)
	}
	if m.ForgetErr != nil {
		return m.ForgetErr
	}
	return nil
}

type MockGraph struct {
	ResolveFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	GetDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	GetVersionDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	DiffDepsFn func(
		old *domain.Arrow,
		new *domain.Arrow,
	) models.DepDiff
	DeclaredFn func(arrow *domain.Arrow) []domain.Namespace
	ServicesFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	ServiceDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}

func (m *MockGraph) Services(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ServicesFn != nil {
		return m.ServicesFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) ServiceDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ServiceDependentsFn != nil {
		return m.ServiceDependentsFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	if m.ResolveFn != nil {
		return m.ResolveFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) GetDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.GetDependentsFn != nil {
		return m.GetDependentsFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) DiffDeps(
	old *domain.Arrow,
	new *domain.Arrow,
) models.DepDiff {
	if m.DiffDepsFn != nil {
		return m.DiffDepsFn(old, new)
	}
	return models.DepDiff{}
}

func (m *MockGraph) Declared(
	arrow *domain.Arrow,
) []domain.Namespace {
	if m.DeclaredFn != nil {
		return m.DeclaredFn(arrow)
	}
	return nil
}

func (m *MockGraph) GetVersionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.GetVersionDependentsFn != nil {
		return m.GetVersionDependentsFn(ctx, ns)
	}
	return nil, nil
}
