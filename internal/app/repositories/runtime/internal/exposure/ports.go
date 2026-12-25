package exposure

import "context"

type Ports interface {
	Expose(
		ctx context.Context,
		owner string,
		names []string,
	) error
	StartRenewal(
		ctx context.Context,
	)
	StopRenewal(
		ctx context.Context,
	) error
}
