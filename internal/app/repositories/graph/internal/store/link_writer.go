package store

import "context"

type LinkWriter interface {
	Save(
		ctx context.Context,
		link ExtensionLinkRow,
	) error
	Delete(
		ctx context.Context,
		extension string,
	) error
}
