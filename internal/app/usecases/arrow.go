package usecases

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/mappers"
	arrowrepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	runtimerepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type ArrowUsecase interface {
	Add(
		ctx context.Context,
		ns domain.Namespace,
	) error

	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
	AdoptInstalled(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) error
	Update(
		ctx context.Context,
		ns domain.Namespace,
	) (models.UpdateResult, error)

	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowListDTO, error)

	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)

	GetDetail(
		ctx context.Context,
		ns domain.Namespace,
	) (*models.ArrowDetailDTO, error)

	MeasureUsage(
		ctx context.Context,
		ns domain.Namespace,
	) (diskusage.Usage, error)

	GetManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*models.ArrowManifestDTO, error)

	GetReadme(
		ctx context.Context,
		ns domain.Namespace,
	) (string, error)

	HasDependents(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)

	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)

	GetDependencies(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)

	Seed(
		ctx context.Context,
		ns domain.Namespace,
		data []byte,
	) error

	ValidateManifest(
		ctx context.Context,
		data []byte,
	) (*models.ValidationResult, error)

	ListChannels(
		ctx context.Context,
		ns domain.Namespace,
	) ([]models.ChannelInfo, error)
}

type arrowUsecase struct {
	arrow     arrowrepo.Arrow
	graph     graph.Graph
	runtime   runtimerepo.Runtime
	lifecycle lifecycle.Lifecycle
}

// NewArrowUsecase wires arrow, graph, and runtime repositories and the
// lifecycle into an ArrowUsecase.
func NewArrowUsecase(
	arrow arrowrepo.Arrow,
	graph graph.Graph,
	runtime runtimerepo.Runtime,
	lc lifecycle.Lifecycle,
) ArrowUsecase {
	return &arrowUsecase{
		arrow:     arrow,
		graph:     graph,
		runtime:   runtime,
		lifecycle: lc,
	}
}

func (u *arrowUsecase) Add(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return u.arrow.Add(ctx, ns)
}

func (u *arrowUsecase) AdoptInstalled(
	ctx context.Context,
	ns domain.Namespace,
	resolvedRef string,
) error {
	return u.arrow.AdoptInstalled(ctx, ns, resolvedRef)
}

func (u *arrowUsecase) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	ns, err := u.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}

	err = u.requireAtRest(ctx, ns)
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		return u.takeOut(ctx, ns)
	}
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}

	hasDeps, err := u.graph.HasDependents(ctx, ns, "")
	if err != nil {
		return fmt.Errorf("remove: check dependents: %w", err)
	}
	if hasDeps {
		return u.refuseRemoval(ctx, ns)
	}
	return u.takeOut(ctx, ns)
}

func (u *arrowUsecase) takeOut(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := u.lifecycle.Withdraw(ctx, ns); err != nil {
		return fmt.Errorf("remove: %w", err)
	}

	return u.arrow.Remove(ctx, ns)
}

func (u *arrowUsecase) requireAtRest(
	ctx context.Context,
	ns domain.Namespace,
) error {
	unsettled := u.runtime.Settle(ctx, ns)
	state, err := u.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if unsettled != nil {
		return fmt.Errorf("settle what its last run left: %w", unsettled)
	}
	if state.IsActive() {
		return apperrors.ErrStateViolation
	}
	if err := u.refuseBeside(ctx, ns); err != nil {
		return err
	}
	return u.runtime.RequireEnded(ctx, ns)
}

func (u *arrowUsecase) refuseBeside(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := u.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime: %w", err)
	}
	if rt != nil && rt.SideRun != nil {
		return apperrors.NewMethodRunning(rt.SideRun.Method)
	}
	return nil
}

func (u *arrowUsecase) refuseRemoval(
	ctx context.Context,
	ns domain.Namespace,
) error {
	dependents, err := u.graph.GetDependents(ctx, ns)
	if err != nil {
		return fmt.Errorf("remove: name dependents: %w", err)
	}
	return fmt.Errorf("remove: %w", apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, dependents))
}

func (u *arrowUsecase) Update(
	ctx context.Context,
	ns domain.Namespace,
) (models.UpdateResult, error) {
	return u.lifecycle.Recheck(ctx, ns)
}

func (u *arrowUsecase) List(
	ctx context.Context,
	userInstalled *bool,
) ([]models.ArrowListDTO, error) {
	views, err := u.arrow.List(ctx, userInstalled)
	if err != nil {
		return nil, err
	}
	for _, view := range views {
		u.fillStates(ctx, view.Versions)
	}
	return mappers.ArrowListDTOsFrom(views, domain.CurrentOS()), nil
}

func (u *arrowUsecase) fillStates(
	ctx context.Context,
	versions []models.VersionView,
) {
	for i, version := range versions {
		versions[i].State = u.stateOf(ctx, version)
	}
}

func (u *arrowUsecase) stateOf(
	ctx context.Context,
	version models.VersionView,
) domain.ArrowState {
	state, err := u.runtime.GetState(ctx, version.Namespace)
	if err != nil {
		return version.State
	}
	return state
}

func (u *arrowUsecase) Get(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return u.arrow.Get(ctx, ns)
}

func (u *arrowUsecase) GetDetail(
	ctx context.Context,
	ns domain.Namespace,
) (*models.ArrowDetailDTO, error) {
	view, err := u.arrow.GetDetail(ctx, ns)
	if err != nil {
		return nil, err
	}
	rt, _ := u.runtime.GetRuntime(ctx, view.Metadata.Namespace)
	if rt != nil {
		view.State = rt.State
		view.ActiveRun = rt.Execution
		view.LastReturn = rt.LastReturn
	}
	detail := mappers.ArrowDetailDTOFrom(view)
	detail.Methods, err = u.lifecycle.Methods(ctx, view.Metadata)
	if err != nil {
		return nil, fmt.Errorf("get detail: %w", err)
	}
	return detail, nil
}

func (u *arrowUsecase) MeasureUsage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	return u.arrow.MeasureUsage(ctx, ns)
}

func (u *arrowUsecase) GetManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*models.ArrowManifestDTO, error) {
	arrow, err := u.arrow.ResolveManifest(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("get manifest: %w", err)
	}
	return mappers.ArrowManifestDTOFrom(arrow), nil
}

func (u *arrowUsecase) GetReadme(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	arrow, err := u.arrow.ResolveManifest(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("get readme: %w", err)
	}
	if arrow.Readme == "" {
		return "", fmt.Errorf("get readme: %w", apperrors.ErrNotFound)
	}
	return arrow.Readme, nil
}

func (u *arrowUsecase) HasDependents(
	ctx context.Context,
	ns domain.Namespace,
	excludeNs domain.Namespace,
) (bool, error) {
	return u.graph.HasDependents(ctx, ns, excludeNs)
}

func (u *arrowUsecase) GetDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return u.graph.GetDependents(ctx, ns)
}

func (u *arrowUsecase) GetDependencies(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	return u.graph.Resolve(ctx, ns)
}

// seededFilename is what a manifest posted to the seed endpoint is cached as.
const seededFilename = "ARROW.md"

// Seed registers posted manifest bytes as a pin of ns's own ref.
func (u *arrowUsecase) Seed(
	ctx context.Context,
	ns domain.Namespace,
	data []byte,
) error {
	return u.arrow.Adopt(ctx, ns, domain.SelectorPin, domain.Resolved{Ref: ns.Ref()}, data, seededFilename)
}

func (u *arrowUsecase) ValidateManifest(
	ctx context.Context,
	data []byte,
) (*models.ValidationResult, error) {
	return u.arrow.ValidateManifest(ctx, data)
}

func (u *arrowUsecase) ListChannels(
	ctx context.Context,
	ns domain.Namespace,
) ([]models.ChannelInfo, error) {
	return u.arrow.ListChannels(ctx, ns)
}
