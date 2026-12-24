package index

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Meta struct {
	Arrow  domain.ArrowMeta
	OS     []domain.OS
	Stars  int
	Source string
	Branch string
}
