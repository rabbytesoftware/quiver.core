package discovery

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ExtensionQuery struct {
	Text   string
	Parent domain.Namespace
	Type   string
}
