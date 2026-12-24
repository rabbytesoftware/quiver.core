package folderrecord

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Folders struct {
	Rows       map[domain.Namespace]Entry
	NestedKept bool
}
