package mocks

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/recommendation"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/auth"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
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
	MoveWorkDirFn func(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	ListFn func(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	GetFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ExistsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	GetDetailFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*models.ArrowDetailView, error)
	GetManifestFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ResolveManifestFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)

	ResolveFoundManifestFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ResolveCataloguedFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	AddFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RemoveFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ValidateManifestFn func(
		ctx context.Context,
		data []byte,
	) (*models.ValidationResult, error)
	MarkInstalledFn func(
		ctx context.Context,
		ns domain.Namespace,
		at time.Time,
	) error
	MarkUninstalledFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkLastUsedFn func(
		ctx context.Context,
		ns domain.Namespace,
		at time.Time,
	) error
	MarkUserInstalledFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	CheckInstalledVersionsFn func(
		ctx context.Context,
	)
	HoldBadgeWhileFn func(
		settling func(ns domain.Namespace) bool,
	)
	WatchVersionsFn        func(ctx context.Context)
	StopWatchingVersionsFn func()
	CheckVersionNowFn      func(
		ctx context.Context,
		ns domain.Namespace,
	)
	ForgetFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ListChannelsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]models.ChannelInfo, error)
	AdoptInstalledFn func(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) error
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
	AdvanceFn func(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
	AdoptFn func(
		ctx context.Context,
		ns domain.Namespace,
		kind domain.SelectorKind,
		resolved domain.Resolved,
		manifest []byte,
		filename string,
	) error
	SearchFn func(
		ctx context.Context,
		q models.SearchQuery,
	) ([]models.CatalogHit, error)
	ShutdownFn     func(ctx context.Context) error
	OnArrowAddedFn func(fn func(
		ctx context.Context,
		ns domain.Namespace,
		arrow domain.Arrow,
	) error) error
	OnArrowUpdatedFn func(fn func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error) error
	OnArrowRemovedFn func(fn func(
		ctx context.Context,
		ns domain.Namespace,
	) error) error
}

func (m *MockArrow) List(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx, userInstalled)
	}
	return nil, nil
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

func (m *MockArrow) GetDetail(
	ctx context.Context,
	ns domain.Namespace,
) (*models.ArrowDetailView, error) {
	if m.GetDetailFn != nil {
		return m.GetDetailFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockArrow) GetManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if m.GetManifestFn != nil {
		return m.GetManifestFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockArrow) ResolveManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if m.ResolveManifestFn != nil {
		return m.ResolveManifestFn(ctx, ns)
	}
	return nil, nil
}

// ResolveCatalogued defaults to the identity so tests that predate namespace
// resolution keep exercising the namespace they passed in.
func (m *MockArrow) ResolveFoundManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if m.ResolveFoundManifestFn != nil {
		return m.ResolveFoundManifestFn(ctx, ns)
	}
	return nil, nil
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

func (m *MockArrow) Search(
	ctx context.Context,
	q models.SearchQuery,
) ([]models.CatalogHit, error) {
	if m.SearchFn != nil {
		return m.SearchFn(ctx, q)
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

func (m *MockArrow) ValidateManifest(
	ctx context.Context,
	data []byte,
) (*models.ValidationResult, error) {
	if m.ValidateManifestFn != nil {
		return m.ValidateManifestFn(ctx, data)
	}
	return nil, nil
}

func (m *MockArrow) MarkInstalled(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	if m.MarkInstalledFn != nil {
		return m.MarkInstalledFn(ctx, ns, at)
	}
	return nil
}

func (m *MockArrow) MarkUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.MarkUninstalledFn != nil {
		return m.MarkUninstalledFn(ctx, ns)
	}
	return nil
}

func (m *MockArrow) MarkLastUsed(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	if m.MarkLastUsedFn != nil {
		return m.MarkLastUsedFn(ctx, ns, at)
	}
	return nil
}

func (m *MockArrow) MeasureUsage(
	_ context.Context,
	_ domain.Namespace,
) (diskusage.Usage, error) {
	return diskusage.Usage{}, nil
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

func (m *MockArrow) CheckVersionNow(
	ctx context.Context,
	ns domain.Namespace,
) {
	if m.CheckVersionNowFn != nil {
		m.CheckVersionNowFn(ctx, ns)
	}
}

func (m *MockArrow) HoldBadgeWhile(
	settling func(ns domain.Namespace) bool,
) {
	if m.HoldBadgeWhileFn != nil {
		m.HoldBadgeWhileFn(settling)
	}
}

func (m *MockArrow) WatchVersions(
	ctx context.Context,
) {
	if m.WatchVersionsFn != nil {
		m.WatchVersionsFn(ctx)
	}
}

func (m *MockArrow) StopWatchingVersions() {
	if m.StopWatchingVersionsFn != nil {
		m.StopWatchingVersionsFn()
	}
}

func (m *MockArrow) CheckInstalledVersions(
	ctx context.Context,
) {
	if m.CheckInstalledVersionsFn != nil {
		m.CheckInstalledVersionsFn(ctx)
	}
}

func (m *MockArrow) Forget(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.ForgetFn != nil {
		return m.ForgetFn(ctx, ns)
	}
	return nil
}

func (m *MockArrow) ListChannels(
	ctx context.Context,
	ns domain.Namespace,
) ([]models.ChannelInfo, error) {
	if m.ListChannelsFn != nil {
		return m.ListChannelsFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockArrow) AdoptInstalled(
	ctx context.Context,
	ns domain.Namespace,
	resolvedRef string,
) error {
	if m.AdoptInstalledFn != nil {
		return m.AdoptInstalledFn(ctx, ns, resolvedRef)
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

func (m *MockArrow) Adopt(
	ctx context.Context,
	ns domain.Namespace,
	kind domain.SelectorKind,
	resolved domain.Resolved,
	manifest []byte,
	filename string,
) error {
	if m.AdoptFn != nil {
		return m.AdoptFn(ctx, ns, kind, resolved, manifest, filename)
	}
	return nil
}

func (m *MockArrow) Shutdown(ctx context.Context) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
	}
	return nil
}

func (m *MockArrow) OnArrowAdded(
	fn func(ctx context.Context, ns domain.Namespace, arrow domain.Arrow) error,
) error {
	if m.OnArrowAddedFn != nil {
		return m.OnArrowAddedFn(fn)
	}
	return nil
}

func (m *MockArrow) OnArrowUpdated(
	fn func(ctx context.Context, ns domain.Namespace, arrow *domain.Arrow) error,
) error {
	if m.OnArrowUpdatedFn != nil {
		return m.OnArrowUpdatedFn(fn)
	}
	return nil
}

func (m *MockArrow) OnArrowRemoved(
	fn func(ctx context.Context, ns domain.Namespace) error,
) error {
	if m.OnArrowRemovedFn != nil {
		return m.OnArrowRemovedFn(fn)
	}
	return nil
}

type MockRuntime struct {
	LookForAppsFn func(ctx context.Context)
	ReadOutputFn  func(ctx context.Context, ns domain.Namespace, method string, since int64, wait bool) (domainRuntime.Output, error)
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
	RuntimeExistsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	StartFn          func(ctx context.Context)
	ShutdownFn       func(ctx context.Context) error
	OnRuntimeEndedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeEndedDurableFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeBegunFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeRecoveredFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeDetachedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimePIDRecordedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeSurfaceSetFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeOutdatedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeOutdatedClearedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	OnRuntimeStepAdvancedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)) error
	ChangeDownloadFn func(
		ns domain.Namespace,
		change domainRuntime.DownloadChange,
	) error
	CancelDownloadFn func(
		ns domain.Namespace,
	) error
	OnRuntimeProgressedFn func(fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	))
	OnRuntimePreinstalledFn func(fn func(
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
	MarkReadyFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ReconcileVersionBadgeFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ClearVersionBadgeFn func(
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

func (m *MockRuntime) ReadOutput(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	since int64,
	wait bool,
) (domainRuntime.Output, error) {
	if m.ReadOutputFn != nil {
		return m.ReadOutputFn(ctx, ns, method, since, wait)
	}
	return domainRuntime.Output{}, nil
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

func (m *MockRuntime) RuntimeExists(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	if m.RuntimeExistsFn != nil {
		return m.RuntimeExistsFn(ctx, ns)
	}
	return false, nil
}

func (m *MockRuntime) Start(ctx context.Context) {
	if m.StartFn != nil {
		m.StartFn(ctx)
	}
}

func (m *MockRuntime) Shutdown(ctx context.Context) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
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

func (m *MockRuntime) OnRuntimeEndedDurable(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeEndedDurableFn != nil {
		return m.OnRuntimeEndedDurableFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeBegun(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeBegunFn != nil {
		return m.OnRuntimeBegunFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeRecovered(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeRecoveredFn != nil {
		return m.OnRuntimeRecoveredFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeDetached(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeDetachedFn != nil {
		return m.OnRuntimeDetachedFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimePIDRecorded(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimePIDRecordedFn != nil {
		return m.OnRuntimePIDRecordedFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeSurfaceSet(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeSurfaceSetFn != nil {
		return m.OnRuntimeSurfaceSetFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeOutdated(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeOutdatedFn != nil {
		return m.OnRuntimeOutdatedFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeOutdatedCleared(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeOutdatedClearedFn != nil {
		return m.OnRuntimeOutdatedClearedFn(fn)
	}
	return nil
}

func (m *MockRuntime) OnRuntimeStepAdvanced(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimeStepAdvancedFn != nil {
		return m.OnRuntimeStepAdvancedFn(fn)
	}
	return nil
}

func (m *MockRuntime) ChangeDownload(
	ns domain.Namespace,
	change domainRuntime.DownloadChange,
) error {
	return m.ChangeDownloadFn(ns, change)
}

func (m *MockRuntime) CancelDownload(
	ns domain.Namespace,
) error {
	return m.CancelDownloadFn(ns)
}

func (m *MockRuntime) OnRuntimeProgressed(
	fn func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) {
	if m.OnRuntimeProgressedFn != nil {
		m.OnRuntimeProgressedFn(fn)
	}
}

func (m *MockRuntime) OnRuntimePreinstalled(
	fn func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) error {
	if m.OnRuntimePreinstalledFn != nil {
		return m.OnRuntimePreinstalledFn(fn)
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

func (m *MockRuntime) ClearVersionBadge(ctx context.Context, ns domain.Namespace) error {
	if m.ClearVersionBadgeFn != nil {
		return m.ClearVersionBadgeFn(ctx, ns)
	}
	return nil
}

func (m *MockRuntime) MarkReady(ctx context.Context, ns domain.Namespace) error {
	if m.MarkReadyFn != nil {
		return m.MarkReadyFn(ctx, ns)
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
	PlaceExtensionFn   func(ctx context.Context, extension, parent domain.Namespace) error
	ReleaseExtensionFn func(ctx context.Context, extension domain.Namespace) error
	ParentOfFn         func(ctx context.Context, extension domain.Namespace) (domain.Namespace, bool, error)
	ResolveFn          func(
		ctx context.Context,
		ns domain.Namespace,
	) (graph.Plan, error)
	UnplanFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (graph.Plan, error)
	HasDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)
	OrphansFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	GetDependentsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	SyncDependenciesFn func(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error
	RemoveDependenciesFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	DiffDepsFn func(old, new *domain.Arrow) graph.DepDiff
}

func (m *MockGraph) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (graph.Plan, error) {
	if m.ResolveFn != nil {
		return m.ResolveFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) Unplan(
	ctx context.Context,
	ns domain.Namespace,
) (graph.Plan, error) {
	if m.UnplanFn != nil {
		return m.UnplanFn(ctx, ns)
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

func (m *MockGraph) Orphans(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.OrphansFn != nil {
		return m.OrphansFn(ctx, ns)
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

func (m *MockGraph) SyncDependencies(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	if m.SyncDependenciesFn != nil {
		return m.SyncDependenciesFn(ctx, ns, arrow)
	}
	return nil
}

func (m *MockGraph) RemoveDependencies(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.RemoveDependenciesFn != nil {
		return m.RemoveDependenciesFn(ctx, ns)
	}
	return nil
}

func (m *MockGraph) DiffDeps(
	old, new *domain.Arrow,
) graph.DepDiff {
	if m.DiffDepsFn != nil {
		return m.DiffDepsFn(old, new)
	}
	return graph.DepDiff{}
}

type MockCascade struct {
	EnqueueFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	DrainFn func(
		ctx context.Context,
	) error
	ShutdownFn func(
		ctx context.Context,
	) error
}

func (m *MockCascade) Enqueue(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.EnqueueFn != nil {
		return m.EnqueueFn(ctx, ns)
	}
	return nil
}

func (m *MockCascade) Drain(
	ctx context.Context,
) error {
	if m.DrainFn != nil {
		return m.DrainFn(ctx)
	}
	return nil
}

func (m *MockCascade) Shutdown(
	ctx context.Context,
) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
	}
	return nil
}

type MockCollection struct {
	FollowFn func(
		ctx context.Context,
		ns domain.Namespace,
		quiver *domain.Collection,
		failedArrows []domain.Namespace,
	) error
	UnfollowFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ListFn func(ctx context.Context) ([]domain.Collection, error)
	GetFn  func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Collection, error)
	IsFollowedFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	ShutdownFn             func(ctx context.Context) error
	OnCollectionFollowedFn func(fn func(
		ctx context.Context,
		q domain.Collection,
	)) error
	OnCollectionUnfollowedFn func(fn func(
		ctx context.Context,
		ns domain.Namespace,
	)) error
}

func (m *MockCollection) Follow(
	ctx context.Context,
	ns domain.Namespace,
	quiver *domain.Collection,
	failedArrows []domain.Namespace,
) error {
	if m.FollowFn != nil {
		return m.FollowFn(ctx, ns, quiver, failedArrows)
	}
	return nil
}

func (m *MockCollection) Unfollow(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.UnfollowFn != nil {
		return m.UnfollowFn(ctx, ns)
	}
	return nil
}

func (m *MockCollection) List(ctx context.Context) ([]domain.Collection, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx)
	}
	return nil, nil
}

func (m *MockCollection) Get(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Collection, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, ns)
	}
	return &domain.Collection{}, nil
}

func (m *MockCollection) IsFollowed(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	if m.IsFollowedFn != nil {
		return m.IsFollowedFn(ctx, ns)
	}
	return false, nil
}

func (m *MockCollection) Shutdown(ctx context.Context) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
	}
	return nil
}

func (m *MockCollection) OnCollectionFollowed(fn func(
	ctx context.Context,
	q domain.Collection,
),
) error {
	if m.OnCollectionFollowedFn != nil {
		return m.OnCollectionFollowedFn(fn)
	}
	return nil
}

func (m *MockCollection) OnCollectionUnfollowed(fn func(
	ctx context.Context,
	ns domain.Namespace,
),
) error {
	if m.OnCollectionUnfollowedFn != nil {
		return m.OnCollectionUnfollowedFn(fn)
	}
	return nil
}

type MockPairingCode struct {
	GenerateFn func(
		ctx context.Context,
		ttl time.Duration,
	) (auth.PairingCode, error)
	ClaimFn func(
		ctx context.Context,
		code string,
		deviceID string,
		label string,
	) error
	ShutdownFn func(ctx context.Context) error
}

func (m *MockPairingCode) Generate(
	ctx context.Context,
	ttl time.Duration,
) (auth.PairingCode, error) {
	if m.GenerateFn != nil {
		return m.GenerateFn(ctx, ttl)
	}
	return auth.PairingCode{}, nil
}

func (m *MockPairingCode) Claim(
	ctx context.Context,
	code string,
	deviceID string,
	label string,
) error {
	if m.ClaimFn != nil {
		return m.ClaimFn(ctx, code, deviceID, label)
	}
	return nil
}

func (m *MockPairingCode) Shutdown(ctx context.Context) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
	}
	return nil
}

type MockDevice struct {
	PairFn func(
		ctx context.Context,
		deviceID string,
		label string,
		tokenHash string,
	) error
	RevokeFn func(
		ctx context.Context,
		deviceID string,
	) error
	TouchFn func(
		ctx context.Context,
		deviceID string,
	) error
	AuthenticateFn func(
		ctx context.Context,
		tokenHash string,
	) (auth.Device, error)
	GetFn func(
		ctx context.Context,
		deviceID string,
	) (auth.Device, error)
	ListFn func(
		ctx context.Context,
	) ([]auth.Device, error)
	ShutdownFn func(ctx context.Context) error
}

func (m *MockDevice) Pair(
	ctx context.Context,
	deviceID string,
	label string,
	tokenHash string,
) error {
	if m.PairFn != nil {
		return m.PairFn(ctx, deviceID, label, tokenHash)
	}
	return nil
}

func (m *MockDevice) Revoke(
	ctx context.Context,
	deviceID string,
) error {
	if m.RevokeFn != nil {
		return m.RevokeFn(ctx, deviceID)
	}
	return nil
}

func (m *MockDevice) Touch(
	ctx context.Context,
	deviceID string,
) error {
	if m.TouchFn != nil {
		return m.TouchFn(ctx, deviceID)
	}
	return nil
}

func (m *MockDevice) Authenticate(
	ctx context.Context,
	tokenHash string,
) (auth.Device, error) {
	if m.AuthenticateFn != nil {
		return m.AuthenticateFn(ctx, tokenHash)
	}
	return auth.Device{}, nil
}

func (m *MockDevice) Get(
	ctx context.Context,
	deviceID string,
) (auth.Device, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, deviceID)
	}
	return auth.Device{}, nil
}

func (m *MockDevice) List(
	ctx context.Context,
) ([]auth.Device, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx)
	}
	return nil, nil
}

func (m *MockDevice) Shutdown(ctx context.Context) error {
	if m.ShutdownFn != nil {
		return m.ShutdownFn(ctx)
	}
	return nil
}

type MockRecommendation struct {
	HomeResult     []recommendation.Shelf
	HomeErr        error
	RefreshingFlag bool
	RefreshCalls   int
	StartCalls     int
	ShutdownErr    error
	ShutdownCalls  int
}

func (m *MockRecommendation) Home(
	_ context.Context,
) ([]recommendation.Shelf, error) {
	return m.HomeResult, m.HomeErr
}

func (m *MockRecommendation) Refresh(
	_ context.Context,
) {
	m.RefreshCalls++
}

func (m *MockRecommendation) Refreshing() bool {
	return m.RefreshingFlag
}

func (m *MockRecommendation) Start(
	_ context.Context,
) {
	m.StartCalls++
}

func (m *MockRecommendation) Shutdown(
	_ context.Context,
) error {
	m.ShutdownCalls++
	return m.ShutdownErr
}

func (m *MockRecommendation) OnHomeRefreshed(
	_ func(ctx context.Context),
) error {
	return nil
}

type MockLifecycle struct {
	InstallFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (bool, error)
	UninstallFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	ExecuteFn func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	UpdateFn func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (bool, error)
	StopFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ResetFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RecheckFn func(
		ctx context.Context,
		ns domain.Namespace,
	) (models.UpdateResult, error)
	SwitchFn func(
		ctx context.Context,
		ns domain.Namespace,
		selector string,
		vars map[string]string,
	) (domain.Namespace, bool, error)
	SettlingFn     func(ns domain.Namespace) bool
	HoldBadgeFn    func(ns domain.Namespace) bool
	UpdateTargetFn func(ns domain.Namespace) (domain.Available, bool)
	DrainFn        func(ctx context.Context) error
	StartFn        func() error
}

func (m *MockLifecycle) Install(ctx context.Context, ns domain.Namespace, vars map[string]string) (bool, error) {
	if m.InstallFn != nil {
		return m.InstallFn(ctx, ns, vars)
	}
	return false, nil
}

func (m *MockLifecycle) Uninstall(ctx context.Context, ns domain.Namespace, vars map[string]string) error {
	if m.UninstallFn != nil {
		return m.UninstallFn(ctx, ns, vars)
	}
	return nil
}

func (m *MockLifecycle) Execute(ctx context.Context, ns domain.Namespace, method string, vars map[string]string) error {
	if m.ExecuteFn != nil {
		return m.ExecuteFn(ctx, ns, method, vars)
	}
	return nil
}

func (m *MockLifecycle) Update(ctx context.Context, ns domain.Namespace, vars map[string]string) (bool, error) {
	if m.UpdateFn != nil {
		return m.UpdateFn(ctx, ns, vars)
	}
	return false, nil
}

func (m *MockLifecycle) Stop(ctx context.Context, ns domain.Namespace) error {
	if m.StopFn != nil {
		return m.StopFn(ctx, ns)
	}
	return nil
}

func (m *MockLifecycle) Reset(ctx context.Context, ns domain.Namespace) error {
	if m.ResetFn != nil {
		return m.ResetFn(ctx, ns)
	}
	return nil
}

func (m *MockLifecycle) Recheck(ctx context.Context, ns domain.Namespace) (models.UpdateResult, error) {
	if m.RecheckFn != nil {
		return m.RecheckFn(ctx, ns)
	}
	return models.UpdateResult{}, nil
}

func (m *MockLifecycle) Settling(ns domain.Namespace) bool {
	if m.SettlingFn != nil {
		return m.SettlingFn(ns)
	}
	return false
}

func (m *MockLifecycle) HoldBadge(ns domain.Namespace) bool {
	if m.HoldBadgeFn != nil {
		return m.HoldBadgeFn(ns)
	}
	return false
}

func (m *MockLifecycle) UpdateTarget(ns domain.Namespace) (domain.Available, bool) {
	if m.UpdateTargetFn != nil {
		return m.UpdateTargetFn(ns)
	}
	return domain.Available{}, false
}

func (m *MockLifecycle) Drain(ctx context.Context) error {
	if m.DrainFn != nil {
		return m.DrainFn(ctx)
	}
	return nil
}

func (m *MockLifecycle) Start() error {
	if m.StartFn != nil {
		return m.StartFn()
	}
	return nil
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

func (m *MockGraph) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, isPlaced bool, err error) {
	if m.ParentOfFn != nil {
		return m.ParentOfFn(ctx, extension)
	}
	return "", false, nil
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

func (m *MockLifecycle) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (row domain.Namespace, updating bool, err error) {
	if m.SwitchFn != nil {
		return m.SwitchFn(ctx, ns, selector, vars)
	}
	return ns.WithRef(selector), false, nil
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

func (m *MockGraph) DependentsNaming(
	ctx context.Context,
	row domain.Namespace,
) ([]domain.Namespace, error) {
	if m.DependentsNamingFn != nil {
		return m.DependentsNamingFn(ctx, row)
	}
	return nil, nil
}
