package moving

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type halfRename struct {
	from      domain.Namespace
	to        domain.Namespace
	isWritten bool
}
