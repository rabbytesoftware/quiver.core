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
	waits Waits,
) (letBack func(), err error) {
	if job.WaitingFor != "" {
		return awaitClosing(ctx, job, names, runtime, waits)
	}
	letBack, isResting, err := look(ctx, job, names, runtime)
	if err != nil {
		return nil, err
	}
	if !isResting {
		return awaitClosing(ctx, job, names, runtime, waits)
	}
	if err := endWait(ctx, job, waits); err != nil {
		letBack()
		return nil, err
	}
	return letBack, nil
}

func awaitClosing(
	ctx context.Context,
	job downloadjob.Job,
	names Names,
	runtime Runtime,
	waits Waits,
) (letBack func(), err error) {
	slog.InfoContext(ctx, "switch: the steps are done, waiting until the app is closed", "ns", job.Namespace, "to", job.SwitchTo)
	isResting := false
	for err == nil && !isResting {
		if err := awaitOnce(ctx, job, names, runtime, waits); err != nil {
			return nil, err
		}
		letBack, isResting, err = look(ctx, job, names, runtime)
	}
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "switch: the app is closed, going on", "ns", job.Namespace, "to", job.SwitchTo)
	return letBack, nil
}

func awaitOnce(
	ctx context.Context,
	job downloadjob.Job,
	names Names,
	runtime Runtime,
	waits Waits,
) error {
	names.Lend(job)
	if err := waits.AwaitClosing(ctx, job.ID, job.Namespace); err != nil {
		return fmt.Errorf("write down that it waits for %s: %w", job.Namespace, err)
	}
	if err := runtime.AwaitRest(ctx, job.Namespace); err != nil {
		return fmt.Errorf("wait until %s has ended: %w", job.Namespace, err)
	}
	return endWait(ctx, job, waits)
}

func endWait(
	ctx context.Context,
	job downloadjob.Job,
	waits Waits,
) error {
	if err := waits.EndWait(ctx, job.ID); err != nil {
		return fmt.Errorf("write down that %s is closed: %w", job.Namespace, err)
	}
	return nil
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
	if err == nil && isResting {
		err = runtime.RequireEnded(ctx, job.Namespace)
	}
	if err != nil || !isResting {
		letBack()
	}
	return letBack, isResting, err
}
