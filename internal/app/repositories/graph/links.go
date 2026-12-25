package graph

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Links struct {
	reader store.LinkReader
	writer store.LinkWriter
}

func NewLinks(
	db *gorm.DB,
) (*Links, error) {
	links, err := store.NewExtensionLinks(db)
	if err != nil {
		return nil, fmt.Errorf("graph: links: %w", err)
	}
	return &Links{reader: links, writer: links}, nil
}

func (l *Links) LinkExtension(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	link := store.ExtensionLinkRow{Extension: extension.String(), Parent: parent.String()}
	if err := l.writer.Save(ctx, link); err != nil {
		return fmt.Errorf("link %s to %s: %w", extension, parent, err)
	}
	return nil
}

func (l *Links) UnlinkExtension(
	ctx context.Context,
	extension domain.Namespace,
) error {
	if err := l.writer.Delete(ctx, extension.String()); err != nil {
		return fmt.Errorf("unlink %s: %w", extension, err)
	}
	return nil
}

func (l *Links) RenameLinked(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := l.writer.Rename(ctx, from.String(), to.String()); err != nil {
		return fmt.Errorf("links of %s: %w", from, err)
	}
	return nil
}

func (l *Links) ExtensionsOf(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	links, err := l.reader.To(ctx, parent.String())
	if err != nil {
		return nil, fmt.Errorf("extensions of %s: %w", parent, err)
	}
	linked := make([]domain.Namespace, len(links))
	for i, link := range links {
		linked[i] = domain.Namespace(link.Extension)
	}
	return linked, nil
}

func (l *Links) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	link, linked, err := l.reader.Of(ctx, extension.String())
	if err != nil {
		return "", false, fmt.Errorf("parent of %s: %w", extension, err)
	}
	return domain.Namespace(link.Parent), linked, nil
}
