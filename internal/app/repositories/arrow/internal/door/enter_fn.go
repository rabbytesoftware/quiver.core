package door

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type EnterFn = func(
	op string,
	ns domain.Namespace,
) (leave func(), err error)
