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
	Rename(
		ctx context.Context,
		from string,
		to string,
	) error
}
