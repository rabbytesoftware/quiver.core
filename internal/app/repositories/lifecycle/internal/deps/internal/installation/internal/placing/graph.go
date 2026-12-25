package placing

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Graph interface {
	Declared(
		arrow *domain.Arrow,
	) []domain.Namespace
}
