package manifest

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Fetched struct {
	Arrow    *domain.Arrow
	Raw      []byte
	Filename string
	Release  domain.Available
	Needs    []domain.Namespace
	Aside    []domain.Namespace
}
