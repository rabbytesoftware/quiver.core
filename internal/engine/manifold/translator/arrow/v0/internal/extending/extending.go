package extending

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Extending struct {
	Extends    *domain.Extends `yaml:"extends"`
	Extensions extensionTypes  `yaml:"extensions"`
}

func (e Extending) Domain() domain.Extending {
	return domain.Extending{Extends: e.Extends, Extensions: e.Extensions}
}
