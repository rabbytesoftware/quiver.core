package exposure

import "context"

type OpenFn func(
	ctx context.Context,
	owner string,
	names []string,
) error
