package index

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Meta struct {
	Arrow         domain.ArrowMeta
	OS            []domain.OS
	Stars         int
	Source        string
	Branch        string
	Extends       domain.Namespace
	ExtensionType string
	Accepts       []domain.ExtensionType
}

func MetaOf(
	arrow domain.Arrow,
) Meta {
	meta := Meta{Arrow: arrow.ArrowMeta, OS: arrow.CompatibleOS()}
	if arrow.Extends == nil {
		meta.Accepts = arrow.Extensions
		return meta
	}
	meta.Extends = arrow.Extends.Arrow
	meta.ExtensionType = arrow.Extends.Type
	return meta
}
