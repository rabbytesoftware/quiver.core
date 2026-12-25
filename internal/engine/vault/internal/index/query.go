package index

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Query struct {
	Text          string
	OS            domain.OS
	Limit         int
	Extends       domain.Namespace
	ExtensionType string
}
