package naming

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Folders interface {
	WorkDirPath(
		ns domain.Namespace,
	) (string, error)
}
