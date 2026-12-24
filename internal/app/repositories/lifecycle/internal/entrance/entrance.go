package entrance

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Entrance interface {
	Naming

	EnterNames(
		op string,
		names ...domain.Namespace,
	) (leave func(), err error)
	RefuseHeld(
		ctx context.Context,
		op string,
		names []domain.Namespace,
	) error
}

type entrance struct {
	names Names
	graph Graph
}

func New(
	names Names,
	graph Graph,
) Entrance {
	return &entrance{names: names, graph: graph}
}

func (e *entrance) EnterName(
	op string,
	ns domain.Namespace,
) (leave func(), err error) {
	return e.names.Enter(op, ns)
}

func (e *entrance) EnterNames(
	op string,
	names ...domain.Namespace,
) (leave func(), err error) {
	return e.names.Enter(op, names...)
}

func (e *entrance) UseName(
	op string,
	ns domain.Namespace,
) (leave func(), err error) {
	return e.names.Use(op, ns)
}

func (e *entrance) EnterNeeds(
	op string,
	arrows ...*domain.Arrow,
) (leave func(), err error) {
	needed := make([][]domain.Namespace, 0, len(arrows))
	for _, arrow := range arrows {
		needed = append(needed, e.graph.Declared(arrow))
	}
	return e.names.Enter(op, slices.Concat(needed...)...)
}

func (e *entrance) RefuseHeld(
	ctx context.Context,
	op string,
	names []domain.Namespace,
) error {
	needed := slices.Clone(names)
	for _, name := range names {
		plan, err := e.graph.Resolve(ctx, name)
		if err != nil {
			return fmt.Errorf("%s: resolve deps of %s: %w", op, name, err)
		}
		needed = append(needed, namesOf(plan)...)
	}
	leave, err := e.names.Enter(op, needed...)
	if err != nil {
		return err
	}
	leave()
	return nil
}

func namesOf(
	plan models.Plan,
) []domain.Namespace {
	names := make([]domain.Namespace, 0, len(plan))
	for _, entry := range plan {
		names = append(names, entry.Namespace)
	}
	return names
}
