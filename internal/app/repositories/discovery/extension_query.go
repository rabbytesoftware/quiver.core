package discovery

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ExtensionQuery struct {
	Text   string
	Parent domain.Namespace
	Type   string
}

func (q ExtensionQuery) asksFor(
	extends *domain.Extends,
) bool {
	if extends == nil || extends.Arrow != q.Parent {
		return false
	}
	return q.Type == "" || extends.Type == q.Type
}
