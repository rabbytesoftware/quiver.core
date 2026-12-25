package store

import "context"

type LinkReader interface {
	To(
		ctx context.Context,
		parent string,
	) ([]ExtensionLinkRow, error)
	Of(
		ctx context.Context,
		extension string,
	) (link ExtensionLinkRow, found bool, err error)
}
