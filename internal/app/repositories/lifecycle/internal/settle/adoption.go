package settle

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type adoption struct {
	arrow  domain.Namespace
	commit string
}
