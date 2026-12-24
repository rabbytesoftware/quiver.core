package catalogued

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func Get(
	ctx context.Context,
	db storage.Store,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	row, found, err := Find(ctx, db, ns)
	if err != nil {
		return nil, fmt.Errorf("reader get: %w", err)
	}
	if !found {
		return nil, fmt.Errorf("reader get %s: %w", ns, apperrors.ErrNotFound)
	}
	return row, nil
}

func Find(
	ctx context.Context,
	db storage.Store,
	ns domain.Namespace,
) (*domain.Arrow, bool, error) {
	vm, err := db.FindByKey(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, false, err
	}
	if vm == nil || len(vm.Versions) == 0 {
		return nil, false, nil
	}
	if ns.Ref() == "" {
		return &vm.Metadata, true, nil
	}

	version, ok := vm.Version(ns)
	if !ok {
		return nil, false, nil
	}
	row := version.Metadata
	row.Namespace = version.Namespace
	return &row, true, nil
}

func Manifest(
	ctx context.Context,
	db storage.Store,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	vm, err := db.FindByKey(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("reader get manifest: %w", err)
	}
	if vm == nil {
		return nil, apperrors.ErrNotFound
	}
	if ns.Ref() == "" {
		return &vm.Metadata, nil
	}

	version, ok := vm.Version(ns)
	if !ok {
		return nil, apperrors.ErrNotFound
	}
	return &version.Metadata, nil
}

func Identity(
	ctx context.Context,
	db storage.Store,
	ns domain.Namespace,
) (domain.Namespace, error) {
	vm, err := db.FindByKey(ctx, ns.BareNamespace().String())
	if err != nil {
		return "", fmt.Errorf("reader resolve catalogued: %w", err)
	}
	if vm == nil || len(vm.Versions) == 0 {
		return "", fmt.Errorf("reader resolve catalogued %s: %w", ns, apperrors.ErrNotFound)
	}
	if ns.Ref() == "" {
		return vm.Versions[0].Namespace, nil
	}

	version, ok := vm.Version(ns)
	if !ok {
		return "", fmt.Errorf("reader resolve catalogued %s: %w", ns, apperrors.ErrNotFound)
	}
	return version.Namespace, nil
}

func Versions(
	ctx context.Context,
	db storage.Store,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	vm, err := db.FindByKey(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("reader versions of %s: %w", ns, err)
	}
	if vm == nil {
		return nil, nil
	}
	versions := make([]domain.Arrow, len(vm.Versions))
	for i, version := range vm.Versions {
		versions[i] = version.Metadata
	}
	return versions, nil
}
