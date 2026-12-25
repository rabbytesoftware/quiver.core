package cataloguing

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Door interface {
	EnterRow(
		op string,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) (leave func(), err error)
}
