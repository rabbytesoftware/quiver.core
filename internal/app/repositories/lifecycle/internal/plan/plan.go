package plan

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Plan func(
	ctx context.Context,
	job downloadjob.Job,
) (planned downloadjob.Job, needed bool, err error)

func ToTarget(
	plan func(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (target domain.Available, needed bool, err error),
) Plan {
	return func(
		ctx context.Context,
		job downloadjob.Job,
	) (downloadjob.Job, bool, error) {
		target, needed, err := plan(ctx, job.Namespace, job.Variables)
		job.Target = target
		return job, needed, err
	}
}
