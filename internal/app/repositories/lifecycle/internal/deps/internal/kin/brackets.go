<<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/brackets.go
package installation
========
package kin
>>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/internal/kin/brackets.go

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Brackets interface {
	Open(
		ctx context.Context,
		ns domain.Namespace,
	) (func(), error)
}
