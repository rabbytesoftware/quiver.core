package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockGraphExtensions struct {
	LinkExtensionFn func(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
	UnlinkExtensionFn func(
		ctx context.Context,
		extension domain.Namespace,
	) error
	RenameLinkedFn func(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	ExtensionsOfFn func(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
	ParentOfFn func(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, linked bool, err error)
}

func (m *MockGraphExtensions) LinkExtension(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	if m.LinkExtensionFn != nil {
		return m.LinkExtensionFn(ctx, extension, parent)
	}
	return nil
}

func (m *MockGraphExtensions) UnlinkExtension(
	ctx context.Context,
	extension domain.Namespace,
) error {
	if m.UnlinkExtensionFn != nil {
		return m.UnlinkExtensionFn(ctx, extension)
	}
	return nil
}

func (m *MockGraphExtensions) RenameLinked(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if m.RenameLinkedFn != nil {
		return m.RenameLinkedFn(ctx, from, to)
	}
	return nil
}

func (m *MockGraphExtensions) ExtensionsOf(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ExtensionsOfFn != nil {
		return m.ExtensionsOfFn(ctx, parent)
	}
	return nil, nil
}

func (m *MockGraphExtensions) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	if m.ParentOfFn != nil {
		return m.ParentOfFn(ctx, extension)
	}
	return "", false, nil
}
