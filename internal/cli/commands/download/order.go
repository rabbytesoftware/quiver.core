package download

import "context"

type order func(
	ctx context.Context,
	id string,
) error
