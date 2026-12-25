package store

import (
	"context"
	"fmt"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (r *storeService) ResolveManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	vm, err := r.db.FindByKey(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("reader resolve manifest: catalog lookup: %w", err)
	}
	if row, ok := cataloguedRow(vm, ns); ok {
		return row, nil
	}

	shared, err, _ := r.flights.Do(ns.String(), func() (any, error) {
		return r.resolveUncatalogued(context.WithoutCancel(ctx), ns)
	})
	if err != nil {
		return nil, err
	}
	arrow := *shared.(*domain.Arrow)
	return &arrow, nil
}

func (r *storeService) ResolveFoundManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return r.found.ResolveManifest(ctx, ns)
}

func (r *storeService) resolveUncatalogued(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if ns.Ref() == "" {
		return r.resolveRefless(ctx, ns)
	}

	arrow, err := r.resolveAtRef(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("reader resolve manifest: %w", err)
	}
	arrow.Namespace = ns
	return arrow, nil
}

func cataloguedRow(
	vm *storage.ViewModel,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	if vm == nil || len(vm.Versions) == 0 {
		return nil, false
	}
	if ns.Ref() == "" {
		row := vm.Metadata
		return &row, true
	}
	vr, ok := findVersionRef(vm.Versions, ns)
	if !ok {
		return nil, false
	}
	row := vr.Metadata
	row.Namespace = vr.Namespace
	return &row, true
}

func (r *storeService) resolveAtRef(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	arrow, err := r.resolveManifest(ctx, ns)
	if err == nil || r.manifold == nil {
		return arrow, err
	}
	_, selected, selErr := r.ResolveInstall(ctx, ns, Preview())
	if selErr != nil {
		return nil, err
	}
	return selected, nil
}

func (r *storeService) ResolveCatalogued(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	vm, err := r.db.FindByKey(ctx, ns.BareNamespace().String())
	if err != nil {
		return "", fmt.Errorf("reader resolve catalogued: %w", err)
	}

	if vm == nil || len(vm.Versions) == 0 {
		return "", fmt.Errorf("reader resolve catalogued %s: %w", ns, apperrors.ErrNotFound)
	}

	if ns.Ref() == "" {
		return vm.Versions[0].Namespace, nil
	}

	if vr, ok := findVersionRef(vm.Versions, ns); ok {
		return vr.Namespace, nil
	}
	return "", fmt.Errorf("reader resolve catalogued %s: %w", ns, apperrors.ErrNotFound)
}

func sameCommitSelector(
	vr storage.VersionRef,
	ns domain.Namespace,
) bool {
	return vr.Metadata.SelectorKind == domain.SelectorCommit &&
		strings.EqualFold(vr.Namespace.Ref(), ns.Ref())
}

func findVersionRef(
	versions []storage.VersionRef,
	ns domain.Namespace,
) (storage.VersionRef, bool) {
	for _, vr := range versions {
		if vr.Namespace.String() == ns.String() || sameCommitSelector(vr, ns) {
			return vr, true
		}
	}
	return storage.VersionRef{}, false
}
