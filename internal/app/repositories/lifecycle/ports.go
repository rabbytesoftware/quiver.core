package lifecycle

import "context"

type Ports interface {
	Reassign(
		ctx context.Context,
		from string,
		to string,
	) error
}
