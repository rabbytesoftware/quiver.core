package detail

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

type Detail interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*models.ArrowDetailView, error)
}

type detail struct {
	db       storage.Store
	manifold manifold.Manifold
	resolve  func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error)
}

func New(
	db storage.Store,
	m manifold.Manifold,
	resolve func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
) Detail {
	return &detail{db: db, manifold: m, resolve: resolve}
}

func (d *detail) Get(
	ctx context.Context,
	ns domain.Namespace,
) (*models.ArrowDetailView, error) {
	vm, err := d.db.FindByKey(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("reader get detail: %w", err)
	}
	if vm == nil {
		return d.preview(ctx, ns)
	}

	version, ok := shown(vm, ns)
	if !ok {
		return d.preview(ctx, ns)
	}
	return &models.ArrowDetailView{
		Metadata:           version.Metadata,
		State:              domain.ArrowStateAbsent,
		LastVersionCheckAt: version.LastVersionCheckAt,
	}, nil
}

func shown(
	vm *storage.ViewModel,
	ns domain.Namespace,
) (storage.VersionRef, bool) {
	if ns.Ref() != "" {
		return vm.Version(ns)
	}
	if len(vm.Versions) == 0 {
		return storage.VersionRef{Metadata: vm.Metadata}, true
	}
	return vm.Versions[0], true
}

func (d *detail) preview(
	ctx context.Context,
	ns domain.Namespace,
) (*models.ArrowDetailView, error) {
	arrow, err := d.resolve(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("reader get detail: %w", err)
	}
	d.classify(ctx, arrow)
	return &models.ArrowDetailView{
		Metadata: *arrow,
		State:    domain.ArrowStateAbsent,
	}, nil
}

func (d *detail) classify(
	ctx context.Context,
	arrow *domain.Arrow,
) {
	selector := arrow.Namespace.Ref()
	if d.manifold == nil || selector == "" || arrow.Resolved.Commit != "" {
		return
	}
	snap, err := d.manifold.Snapshot(ctx, arrow.Namespace)
	if err != nil {
		return
	}
	kind, err := manifold.ClassifySelector(selector, snap)
	if err != nil {
		return
	}
	arrow.SelectorKind = kind
}
