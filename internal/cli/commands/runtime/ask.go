package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
)

type ask func(
	ctx context.Context,
	cli *client.Client,
) (jobID string, started bool, err error)

func toRun(
	ns string,
	method string,
	vars map[string]string,
) ask {
	return func(
		ctx context.Context,
		cli *client.Client,
	) (string, bool, error) {
		return cli.ExecuteMethod(ctx, ns, method, vars)
	}
}
