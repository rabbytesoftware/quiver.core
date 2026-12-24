package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Extension struct {
	Extends       domain.Namespace       `json:"extends,omitempty"`
	ExtensionType string                 `json:"extension_type,omitempty"`
	Accepts       []domain.ExtensionType `json:"accepts,omitempty"`
}

func ExtensionOf(
	arrow domain.Arrow,
) Extension {
	if arrow.Extends == nil {
		return Extension{Accepts: arrow.Extensions}
	}
	return Extension{Extends: arrow.Extends.Arrow, ExtensionType: arrow.Extends.Type}
}
