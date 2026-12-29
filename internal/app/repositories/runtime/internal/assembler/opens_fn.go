package assembler

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type OpensFn func(
	arrow domain.Arrow,
	target domain.Target,
	method string,
) []string
