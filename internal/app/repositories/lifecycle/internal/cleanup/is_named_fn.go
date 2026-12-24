package cleanup

import "context"

type IsNamedFn = func(
	ctx context.Context,
) (bool, error)
