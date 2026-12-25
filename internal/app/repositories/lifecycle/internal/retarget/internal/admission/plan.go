package admission

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Plan struct {
	IsInstalled bool
	Added       []domain.Namespace
	Retired     []domain.Namespace
}
