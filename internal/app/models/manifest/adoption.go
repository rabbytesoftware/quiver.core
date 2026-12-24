package manifest

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Adoption struct {
	Identity domain.Namespace
	Kind     domain.SelectorKind
	Resolved domain.Resolved
	Manifest []byte
	Filename string
}
