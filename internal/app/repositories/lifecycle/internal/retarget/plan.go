package retarget

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type plan struct {
	isInstalled bool
	added       []domain.Namespace
	retired     []domain.Namespace
}
