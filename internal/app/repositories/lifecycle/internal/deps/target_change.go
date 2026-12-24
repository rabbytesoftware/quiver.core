package deps

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type TargetChange struct {
	Added   []domain.Namespace
	Retired []domain.Namespace
}
