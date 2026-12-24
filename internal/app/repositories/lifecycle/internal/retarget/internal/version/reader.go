package version

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Reader interface {
	Newest(
		ctx context.Context,
		job downloadjob.Job,
	) (manifest.Fetched, error)
	Again(
		ctx context.Context,
		job downloadjob.Job,
	) (manifest.Fetched, error)
	Of(
		ctx context.Context,
		job downloadjob.Job,
	) (manifest.Fetched, error)
}

type reader struct {
	arrow     Arrow
	manifests Manifests
}

func NewReader(
	arrow Arrow,
	manifests Manifests,
) Reader {
	return &reader{arrow: arrow, manifests: manifests}
}

func (r *reader) Newest(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	target, err := r.arrow.FetchVersion(ctx, job.SwitchTo)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if err := r.manifests.KeepTarget(job.Namespace, target); err != nil {
		return manifest.Fetched{}, err
	}
	return target, nil
}

func (r *reader) Again(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	known, err := r.Of(ctx, job)
	if err != nil {
		return manifest.Fetched{}, err
	}
	target, err := r.arrow.RefetchVersion(ctx, job.SwitchTo, job.Target)
	if err != nil {
		return manifest.Fetched{}, err
	}
	target.Arrow.SelectorKind = known.Arrow.SelectorKind
	target.Arrow.Resolved = known.Arrow.Resolved
	if err := r.manifests.KeepTarget(job.Namespace, target); err != nil {
		return manifest.Fetched{}, err
	}
	return target, nil
}

func (r *reader) Of(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	kept := r.manifests.Target(job.Namespace, job.Target)
	if kept != nil {
		return *kept, nil
	}
	target, err := r.Newest(ctx, job)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if target.Release != job.Target {
		return manifest.Fetched{}, fmt.Errorf("%s stands at another release: %w", job.SwitchTo, apperrors.ErrReleaseMoved)
	}
	return target, nil
}
