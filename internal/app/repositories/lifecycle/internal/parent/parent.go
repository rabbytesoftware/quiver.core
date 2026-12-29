package parent

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

type Arrow interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ListRepository(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
}

type Graph interface {
	PlaceExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
	ReleaseExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error
}

type Parents interface {
	Place(
		ctx context.Context,
		extension domain.Namespace,
	) error
	Release(
		ctx context.Context,
		extension domain.Namespace,
	) error
}

type parents struct {
	arrow   Arrow
	graph   Graph
	stateOf func(ctx context.Context, ns domain.Namespace) (domain.ArrowState, error)
	open    func(ctx context.Context, ns domain.Namespace) (func(), error)
}

func New(
	arrow Arrow,
	graph Graph,
	stateOf func(ctx context.Context, ns domain.Namespace) (domain.ArrowState, error),
	open func(ctx context.Context, ns domain.Namespace) (func(), error),
) Parents {
	return &parents{arrow: arrow, graph: graph, stateOf: stateOf, open: open}
}

func (p *parents) Place(
	ctx context.Context,
	extension domain.Namespace,
) error {
	row, err := p.arrow.Get(ctx, extension)
	if err != nil {
		return fmt.Errorf("get %s: %w", extension, err)
	}
	if row == nil || row.Extends == nil {
		return nil
	}
	state, err := p.stateOf(ctx, extension)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state == domain.ArrowStateInstalling {
		return nil
	}
	chosen, err := p.choose(ctx, *row)
	if err != nil {
		return err
	}
	return p.placeIn(ctx, extension, chosen)
}

func (p *parents) Release(
	ctx context.Context,
	extension domain.Namespace,
) error {
	closeBracket, err := p.open(ctx, extension)
	if err != nil {
		return err
	}
	defer closeBracket()
	state, err := p.stateOf(ctx, extension)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if !state.IsGone() {
		return nil
	}
	return p.graph.ReleaseExtension(ctx, extension)
}

func (p *parents) choose(
	ctx context.Context,
	extension domain.Arrow,
) (domain.Namespace, error) {
	installed, err := p.installedVersions(ctx, extension.Extends.Arrow)
	if err != nil {
		return "", err
	}
	if len(installed) == 0 {
		return "", missing(extension.Extends.Arrow)
	}
	for _, version := range installed {
		if len(problemsIn(extension, version)) == 0 {
			return version.Namespace, nil
		}
	}
	return "", apperrors.FromExtensionFit(extension.Namespace, problemsIn(extension, installed...))
}

func (p *parents) installedVersions(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Arrow, error) {
	rows, err := p.arrow.ListRepository(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("versions of %s: %w", parent, err)
	}
	var installed []domain.Arrow
	for _, row := range rows {
		if row.Namespace.BareNamespace() != parent {
			continue
		}
		state, err := p.stateOf(ctx, row.Namespace)
		if err != nil {
			return nil, fmt.Errorf("get state of %s: %w", row.Namespace, err)
		}
		if state.TakesExtensions() {
			installed = append(installed, row)
		}
	}
	slices.SortStableFunc(installed, func(a, b domain.Arrow) int {
		return b.LastUsedAt.Compare(a.LastUsedAt)
	})
	return installed, nil
}

func (p *parents) placeIn(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	closeBracket, err := p.open(ctx, parent)
	if err != nil {
		return err
	}
	defer closeBracket()
	state, err := p.stateOf(ctx, parent)
	if err != nil {
		return fmt.Errorf("get state of %s: %w", parent, err)
	}
	if !state.TakesExtensions() {
		return missing(parent)
	}
	return p.graph.PlaceExtension(ctx, extension, parent)
}

func problemsIn(
	extension domain.Arrow,
	versions ...domain.Arrow,
) manifold.RuleErrors {
	return manifold.ExtensionFit(versions, extension.Extends.Arrow, extension, domain.CurrentOS())
}

func missing(
	parent domain.Namespace,
) error {
	return apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{parent})
}
