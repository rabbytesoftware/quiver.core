package graph

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type extensions struct {
	reader store.LinkReader
	writer store.LinkWriter
}

func (e *extensions) LinkExtension(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	link := store.ExtensionLinkRow{Extension: extension.String(), Parent: parent.String()}
	if err := e.writer.Save(ctx, link); err != nil {
		return fmt.Errorf("link %s to %s: %w", extension, parent, err)
	}
	return nil
}

func (e *extensions) UnlinkExtension(
	ctx context.Context,
	extension domain.Namespace,
) error {
	if err := e.writer.Delete(ctx, extension.String()); err != nil {
		return fmt.Errorf("unlink %s: %w", extension, err)
	}
	return nil
}

func (e *extensions) ExtensionsOf(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	links, err := e.reader.To(ctx, parent.String())
	if err != nil {
		return nil, fmt.Errorf("extensions of %s: %w", parent, err)
	}
	linked := make([]domain.Namespace, len(links))
	for i, link := range links {
		linked[i] = domain.Namespace(link.Extension)
	}
	return linked, nil
}

func (e *extensions) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	link, linked, err := e.reader.Of(ctx, extension.String())
	if err != nil {
		return "", false, fmt.Errorf("parent of %s: %w", extension, err)
	}
	return domain.Namespace(link.Parent), linked, nil
}
