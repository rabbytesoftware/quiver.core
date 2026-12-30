package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type MockArrow struct {
	ListRepositoryFn func(ctx context.Context, ns domain.Namespace) ([]domain.Arrow, error)
	ResolveReleaseFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	SaveFn func(
		ctx context.Context,
		row domain.Arrow,
	) error
	AddFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RemoveFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MoveWorkDirFn func(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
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
	RefreshToTargetFn func(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	AddDependencyFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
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

// ResolveCatalogued defaults to the identity so tests that predate namespace
// resolution keep exercising the namespace they passed in.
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
	return nil, nil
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
	LookForAppsFn func(ctx context.Context)
	TakeOverFn    func(
		ctx context.Context,
		from domain.Namespace,
		row *domain.Arrow,
		lastRun *domainRuntime.Return,
	) error
	BeginInstallFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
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
	BeginUpdateFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
		targetRef string,
	) error
	OnRuntimeEndedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	GetStateFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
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
	ReconcileVersionBadgeFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ForgetFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ForgottenNamespaces []domain.Namespace
	ForgetErr           error
}

func (m *MockRuntime) BeginInstall(ctx context.Context, ns domain.Namespace, vars map[string]string) error {
	if m.BeginInstallFn != nil {
		return m.BeginInstallFn(ctx, ns, vars)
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

func (m *MockRuntime) BeginUpdate(ctx context.Context, ns domain.Namespace, vars map[string]string, targetRef string) error {
	if m.BeginUpdateFn != nil {
		return m.BeginUpdateFn(ctx, ns, vars, targetRef)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeEnded(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeEndedFn != nil {
		return m.OnRuntimeEndedFn(fn)
	}
	return nil
}

func (m *MockRuntime) LookForApps(
	ctx context.Context,
) {
	if m.LookForAppsFn != nil {
		m.LookForAppsFn(ctx)
	}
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

func (m *MockRuntime) GetRuntime(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	if m.GetRuntimeFn != nil {
		return m.GetRuntimeFn(ctx, ns)
	}
	state, err := m.GetState(ctx, ns)
	if err != nil || state == domain.ArrowStateAbsent || state == "" {
		return nil, err
	}
	return &domainRuntime.ArrowRuntime{Ref: ns, State: state}, nil
}

func (m *MockRuntime) ListenEnded(
	ctx context.Context,
	ns domain.Namespace,
) (<-chan domainRuntime.ArrowRuntime, func(), error) {
	if m.ListenEndedFn != nil {
		return m.ListenEndedFn(ctx, ns)
	}
	ch := make(chan domainRuntime.ArrowRuntime, 1)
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
	DependentsNamingFn func(
		ctx context.Context,
		row domain.Namespace,
	) ([]domain.Namespace, error)
	ExtensionsOfFn     func(ctx context.Context, parent domain.Namespace) ([]domain.Namespace, error)
	ParentOfFn         func(ctx context.Context, extension domain.Namespace) (domain.Namespace, bool, error)
	PlaceExtensionFn   func(ctx context.Context, extension, parent domain.Namespace) error
	ReleaseExtensionFn func(ctx context.Context, extension domain.Namespace) error
	ResolveFn          func(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	HasDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)
	GetDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	DiffDepsFn func(old, new *domain.Arrow) models.DepDiff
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

func (m *MockGraph) HasDependents(
	ctx context.Context,
	ns domain.Namespace,
	excludeNs domain.Namespace,
) (bool, error) {
	if m.HasDependentsFn != nil {
		return m.HasDependentsFn(ctx, ns, excludeNs)
	}
	return false, nil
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
	old, new *domain.Arrow,
) models.DepDiff {
	if m.DiffDepsFn != nil {
		return m.DiffDepsFn(old, new)
	}
	return models.DepDiff{}
}

func (m *MockGraph) PlaceExtension(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	if m.PlaceExtensionFn != nil {
		return m.PlaceExtensionFn(ctx, extension, parent)
	}
	return nil
}

func (m *MockGraph) ReleaseExtension(
	ctx context.Context,
	extension domain.Namespace,
) error {
	if m.ReleaseExtensionFn != nil {
		return m.ReleaseExtensionFn(ctx, extension)
	}
	return nil
}

func (m *MockArrow) ListRepository(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	if m.ListRepositoryFn != nil {
		return m.ListRepositoryFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) ExtensionsOf(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ExtensionsOfFn != nil {
		return m.ExtensionsOfFn(ctx, parent)
	}
	return nil, nil
}

func (m *MockArrow) Add(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.AddFn != nil {
		return m.AddFn(ctx, ns)
	}
	return nil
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

func (m *MockArrow) MoveWorkDir(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if m.MoveWorkDirFn != nil {
		return m.MoveWorkDirFn(ctx, from, to)
	}
	return nil
}

func (m *MockArrow) ResolveRelease(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if m.ResolveReleaseFn != nil {
		return m.ResolveReleaseFn(ctx, ns)
	}
	return &domain.Arrow{Namespace: ns}, nil
}

func (m *MockArrow) Save(
	ctx context.Context,
	row domain.Arrow,
) error {
	if m.SaveFn != nil {
		return m.SaveFn(ctx, row)
	}
	return nil
}

func (m *MockRuntime) TakeOver(
	ctx context.Context,
	from domain.Namespace,
	row *domain.Arrow,
	lastRun *domainRuntime.Return,
) error {
	if m.TakeOverFn != nil {
		return m.TakeOverFn(ctx, from, row, lastRun)
	}
	return nil
}

func (m *MockGraph) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, isPlaced bool, err error) {
	if m.ParentOfFn != nil {
		return m.ParentOfFn(ctx, extension)
	}
	return "", false, nil
}

func (m *MockGraph) DependentsNaming(
	ctx context.Context,
	row domain.Namespace,
) ([]domain.Namespace, error) {
	if m.DependentsNamingFn != nil {
		return m.DependentsNamingFn(ctx, row)
	}
	return nil, nil
}
