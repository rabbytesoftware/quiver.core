package rest

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func Await(
	ctx context.Context,
	job downloadjob.Job,
	names Names,
	runtime Runtime,
) (letBack func(), err error) {
	letBack, isResting, err := look(ctx, job, names, runtime)
	if err != nil || isResting {
		return letBack, err
	}
	slog.InfoContext(ctx, "switch: the steps are done, waiting until the app is closed", "ns", job.Namespace, "to", job.SwitchTo)
	for err == nil && !isResting {
		names.Lend(job)
		if err := runtime.AwaitRest(ctx, job.Namespace); err != nil {
			return nil, fmt.Errorf("wait until %s has ended: %w", job.Namespace, err)
		}
		letBack, isResting, err = look(ctx, job, names, runtime)
	}
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "switch: the app is closed, going on", "ns", job.Namespace, "to", job.SwitchTo)
	return letBack, nil
}

func look(
	ctx context.Context,
	job downloadjob.Job,
	names Names,
	runtime Runtime,
) (letBack func(), isResting bool, err error) {
	if err := names.Take(ctx, job); err != nil {
		return nil, false, err
	}
	letBack = runtime.LeaveApps(ctx, job.Names()...)
	isResting, err = runtime.IsAtRest(ctx, job.Namespace)
	if err != nil || !isResting {
		letBack()
	}
	return letBack, isResting, err
}
