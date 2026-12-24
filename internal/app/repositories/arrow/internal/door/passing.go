package door

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Passing interface {
	EnterRow(
		op string,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) (leave func(), err error)
	UseName(
		op string,
		ns domain.Namespace,
	) (leave func(), err error)
	EnterNeeds(
		op string,
		arrows ...*domain.Arrow,
	) (leave func(), err error)
}
