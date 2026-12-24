package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Release struct {
	SelectorKind domain.SelectorKind
	Target       domain.Available
	Manifest     []byte
	Filename     string
}
