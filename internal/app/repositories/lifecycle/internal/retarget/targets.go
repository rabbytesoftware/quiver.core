package retarget

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type targets struct {
	arrow     Arrow
	manifests Manifests
}

func (t *targets) newest(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	target, err := t.arrow.FetchVersion(ctx, job.SwitchTo)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if err := t.manifests.KeepTarget(job.Namespace, target); err != nil {
		return manifest.Fetched{}, err
	}
	return target, nil
}

func (t *targets) of(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	kept := t.manifests.Target(job.Namespace, job.Target)
	if kept != nil {
		return *kept, nil
	}
	target, err := t.newest(ctx, job)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if target.Release != job.Target {
		return manifest.Fetched{}, fmt.Errorf("%s stands at another release: %w", job.SwitchTo, apperrors.ErrReleaseMoved)
	}
	return target, nil
}
